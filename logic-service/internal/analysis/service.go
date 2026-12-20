package analysis

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	"jobportal/logic-service/internal/applications"
	"jobportal/logic-service/internal/model"
	"time"
)

type Service struct {
	pb.UnimplementedAnalysesServer
	DB    *gorm.DB
	Model model.Matcher
	Name  string
}

var unavailable = status.Error(codes.Unavailable, "analysis storage unavailable")

func (s *Service) read(db *gorm.DB, id uint64) (*pb.AnalysisStatus, error) {
	var r struct {
		State, ErrorCode, Model, PromptVersion, ResultJSON string
		ElapsedMs, InputTokens, OutputTokens               int32
		Expired                                            bool
	}
	q := db.Raw(`SELECT *, updated_at < UTC_TIMESTAMP(3)-INTERVAL 90 SECOND AS expired
 FROM analyses WHERE application_id=?`, id).Scan(&r)
	if q.Error != nil {
		return nil, unavailable
	}
	if q.RowsAffected == 0 {
		return &pb.AnalysisStatus{State: "IDLE", Model: s.Name}, nil
	}
	out := &pb.AnalysisStatus{State: r.State, ErrorCode: r.ErrorCode, Model: r.Model, PromptVersion: r.PromptVersion, ElapsedMs: r.ElapsedMs, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens}
	if r.State == "RUNNING" && r.Expired {
		out.State = "FAILED"
		out.ErrorCode = "EXPIRED"
	}
	if out.State == "SUCCEEDED" {
		if json.Unmarshal([]byte(r.ResultJSON), &out.Result) != nil || out.Result == nil {
			return nil, unavailable
		}
	} else if out.State == "FAILED" {
		out.Model = s.Name
	}
	return out, nil
}
func (s *Service) GetAnalysis(ctx context.Context, ref *pb.ApplicationRef) (*pb.AnalysisStatus, error) {
	if _, err := applications.ForHR(ctx, s.DB, ref); err != nil {
		return nil, err
	}
	return s.read(s.DB.WithContext(ctx), ref.Id)
}

// Serialize claims on the parent row even if the analysis row doesn't exist yet.
// Never hold a database transaction open during a model call.
func (s *Service) claim(ctx context.Context, id uint64, attempt string) (*pb.AnalysisStatus, error) {
	var cached *pb.AnalysisStatus
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked uint64
		if tx.Raw("SELECT id FROM applications WHERE id=? FOR UPDATE", id).Scan(&locked).Error != nil || locked != id {
			return unavailable
		}
		prev, err := s.read(tx, id)
		if err != nil {
			return err
		}
		switch prev.State {
		case "SUCCEEDED":
			cached = prev
			return nil
		case "RUNNING":
			return status.Error(codes.AlreadyExists, "in progress")
		}
		if s.Model == nil {
			return status.Error(codes.FailedPrecondition, "no model")
		}
		if prev.State == "IDLE" {
			return tx.Exec(`INSERT INTO analyses(application_id,state,attempt_id,model,prompt_version,updated_at)
 VALUES(?,'RUNNING',?,?,?,UTC_TIMESTAMP(3))`, id, attempt, s.Name, model.PromptVersion).Error
		}
		return tx.Exec(`UPDATE analyses SET state='RUNNING',model=?,prompt_version=?,attempt_id=?,error_code='',
 elapsed_ms=0,input_tokens=0,output_tokens=0,updated_at=UTC_TIMESTAMP(3) WHERE application_id=?`, s.Name, model.PromptVersion, attempt, id).Error
	})
	if err != nil && status.Code(err) == codes.Unknown {
		return nil, unavailable
	}
	return cached, err
}

// Disconnection must not prevent recording a terminal state. An older attempt
// cannot replace a newer run or undo a successful write.
func (s *Service) finish(id uint64, attempt string, out *pb.AnalysisStatus) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var value any
	if out.Result != nil {
		b, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(out.Result)
		if err != nil {
			return unavailable
		}
		value = string(b)
	}
	q := s.DB.WithContext(ctx).Exec(`UPDATE analyses SET state=?,result_json=?,error_code=?,elapsed_ms=?,input_tokens=?,output_tokens=?,updated_at=UTC_TIMESTAMP(3)
 WHERE application_id=? AND attempt_id=? AND state='RUNNING'`, out.State, value, out.ErrorCode, out.ElapsedMs, out.InputTokens, out.OutputTokens, id, attempt)
	if q.Error != nil || q.RowsAffected != 1 {
		return unavailable
	}
	return nil
}

func (s *Service) Analyze(ref *pb.ApplicationRef, stream grpc.ServerStreamingServer[pb.AnalysisEvent]) error {
	return s.run(stream.Context(), ref, stream.Send)
}
func (s *Service) run(ctx context.Context, ref *pb.ApplicationRef, send func(*pb.AnalysisEvent) error) error {
	row, err := applications.ForHR(ctx, s.DB, ref)
	if err != nil {
		return err
	}
	detail, err := applications.Detail(row)
	if err != nil {
		return err
	}
	attempt := rand.Text()
	cached, err := s.claim(ctx, ref.Id, attempt)
	if err != nil {
		return err
	}
	if cached != nil {
		return send(&pb.AnalysisEvent{Kind: "result", Analysis: cached})
	}
	started := time.Now()
	out := &pb.AnalysisStatus{State: "FAILED", Model: s.Name, PromptVersion: model.PromptVersion}
	save := func() error {
		out.ElapsedMs = int32(time.Since(started).Milliseconds())
		return s.finish(ref.Id, attempt, out)
	}
	progress := func(stage string) error {
		err := send(&pb.AnalysisEvent{Kind: "progress", Stage: stage})
		if err != nil {
			out.ErrorCode = "CANCELLED"
			if dbErr := save(); dbErr != nil {
				return dbErr
			}
		}
		return err
	}
	if err = progress("snapshot"); err != nil {
		return err
	}
	in := sanitized(detail)
	if err = progress("request"); err != nil {
		return err
	}
	call, cancel := context.WithTimeout(ctx, 45*time.Second)
	response, err := s.Model.Match(call, in)
	cancel()
	out.InputTokens = response.InputTokens
	out.OutputTokens = response.OutputTokens
	var result *Result
	if err == nil {
		if err = progress("validate"); err != nil {
			return err
		}
		result, err = Validate(response.Content)
	}
	kind := "error"
	if err != nil {
		out.ErrorCode = publicCode(err)
	} else {
		if err = progress("save"); err != nil {
			return err
		}
		out.Result = &pb.MatchResult{Score: result.Score, Highlights: result.Highlights, Gaps: result.Gaps, Questions: result.Questions}
		out.State = "SUCCEEDED"
		kind = "result"
	}
	if err = save(); err != nil {
		return err
	}
	return send(&pb.AnalysisEvent{Kind: kind, Analysis: out})
}
func publicCode(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "CANCELLED"
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	}
	for _, safe := range []error{model.ErrAuth, model.ErrBalance, model.ErrConfig, model.ErrRate, model.ErrFormat} {
		if errors.Is(err, safe) {
			return safe.Error()
		}
	}
	return "MODEL_UNAVAILABLE"
}
