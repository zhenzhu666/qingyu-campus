//go:build integration

package analysis

import (
	"context"
	"crypto/rand"
	"errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/applications"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/db"
	"jobportal/logic-service/internal/jobs"
	"jobportal/logic-service/internal/model"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

type stub func(context.Context, model.Input) (model.Response, error)

func (f stub) Match(c context.Context, i model.Input) (model.Response, error) { return f(c, i) }
func TestAttempts(t *testing.T) {
	if os.Getenv("DB_ADDR") != "127.0.0.1:13307" || os.Getenv("DB_NAME") != "jobportal_test" {
		t.Fatal("requires isolated test DB")
	}
	sql, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	must := func(r *gorm.DB) {
		t.Helper()
		if r.Error != nil {
			t.Fatal(r.Error)
		}
	}
	user := func(role string) (context.Context, uint64) {
		email := rand.Text() + "@example.invalid"
		must(sql.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,'!',?)", email, role))
		var id uint64
		must(sql.Raw("SELECT id FROM users WHERE email=?", email).Scan(&id))
		key := []byte(rand.Text() + rand.Text())
		raw, err := token.Issue(key, id, role)
		if err != nil {
			t.Fatal(err)
		}
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+raw))
		var signed context.Context
		_, err = auth.Interceptor(key)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "test"}, func(c context.Context, _ any) (any, error) { signed = c; return nil, nil })
		if err != nil {
			t.Fatal(err)
		}
		return signed, id
	}
	hr, id := user(token.HR)
	other, _ := user(token.HR)
	student, sid := user(token.Student)
	must(sql.Exec("INSERT INTO resumes(student_id,revision,confirmed_json,confirmed_key) VALUES(?,2,?,?)", sid, `{"fields":{"projects":"A","name":"Lin"}}`, "resumes/"+rand.Text()+".pdf"))
	fixture := func() *pb.ApplicationRef {
		j := jobs.Job{HRID: id, Title: "AI test", Status: "OPEN", City: "武汉", Description: "测试", Requirements: "Go"}
		must(sql.Create(&j))
		a, err := (&applications.Service{DB: sql}).Apply(student, &pb.ApplyRequest{JobId: j.ID})
		if err != nil {
			t.Fatal(err)
		}
		must(sql.Exec("UPDATE jobs SET status='CLOSED',requirements='Python' WHERE id=?", j.ID))
		return &pb.ApplicationRef{Id: a.Id, JobId: j.ID}
	}
	ref, second := fixture(), fixture()
	must(sql.Exec("UPDATE resumes SET confirmed_json=? WHERE student_id=?", `{"fields":{"projects":"B"}}`, sid))
	var calls atomic.Int32
	start := make(chan struct{})
	release := make(chan struct{})
	good := model.Response{Content: `{"score":88,"highlights":["A"],"gaps":[],"questions":["Go?"]}`, InputTokens: 100}
	s := Service{DB: sql, Name: "test", Model: stub(func(ctx context.Context, i model.Input) (model.Response, error) {
		if i.Requirements != "Go" || i.Projects != "A" {
			t.Error("snapshot drift")
		}
		if calls.Add(1) == 1 {
			close(start)
			<-release
		}
		return good, nil
	})}
	send := func(e *pb.AnalysisEvent) error { return nil }
	for _, x := range []struct {
		ctx  context.Context
		ref  *pb.ApplicationRef
		code codes.Code
	}{
		{other, ref, codes.NotFound}, {hr, &pb.ApplicationRef{JobId: second.JobId, Id: ref.Id}, codes.NotFound}, {student, ref, codes.PermissionDenied}} {
		if status.Code(s.run(x.ctx, x.ref, send)) != x.code {
			t.Fatal("auth")
		}
		if _, err := s.GetAnalysis(x.ctx, x.ref); status.Code(err) != x.code {
			t.Fatal("read auth")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unauthorized invocation")
	}
	done := make(chan error, 1)
	go func() {
		done <- s.run(hr, ref, func(e *pb.AnalysisEvent) error {
			if e.Kind == "result" {
				return errors.New("lost terminal")
			}
			return nil
		})
	}()
	select {
	case <-start:
	case err := <-done:
		t.Fatalf("ended early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("stalled")
	}
	if code := status.Code(s.run(hr, ref, send)); code != codes.AlreadyExists {
		t.Fatal(code)
	}
	close(release)
	if <-done == nil {
		t.Fatal("terminal should fail")
	}
	got, err := s.GetAnalysis(hr, ref)
	if err != nil || got.State != "SUCCEEDED" || got.Result.Score != 88 {
		t.Fatal("lost saved result", err)
	}
	if s.run(hr, ref, send) != nil || calls.Load() != 1 {
		t.Fatal("repeat billing")
	}
	var state string
	must(sql.Raw("SELECT status FROM applications WHERE id=?", ref.Id).Scan(&state))
	if state != "SUBMITTED" {
		t.Fatal("read status changed")
	}
	old := s.Model
	s.Model = nil
	if status.Code(s.run(hr, second, send)) != codes.FailedPrecondition {
		t.Fatal("missing model must fail before progress")
	}
	if s.run(hr, ref, send) != nil {
		t.Fatal("cache inaccessible when disabled")
	}
	s.Model = stub(func(ctx context.Context, i model.Input) (model.Response, error) {
		return model.Response{}, model.ErrRate
	})
	if err := s.run(hr, second, send); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		r, err := s.GetAnalysis(hr, second)
		if err != nil || r.ErrorCode != want || r.State != "FAILED" {
			t.Fatal(r, err, want)
		}
	}
	check("RATE_LIMIT")
	s.Model = stub(func(context.Context, model.Input) (model.Response, error) {
		return model.Response{}, context.DeadlineExceeded
	})
	var events []string
	if err := s.run(hr, second, func(e *pb.AnalysisEvent) error { events = append(events, e.Kind); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0] != "progress" || events[1] != "progress" || events[2] != "error" {
		t.Fatalf("timeout events %v", events)
	}
	check("TIMEOUT")
	s.Model = old
	if err := s.run(hr, second, func(e *pb.AnalysisEvent) error { return context.Canceled }); err == nil {
		t.Fatal("disconnect")
	}
	check("CANCELLED")
	must(sql.Exec("UPDATE analyses SET state='RUNNING',attempt_id='old',updated_at=UTC_TIMESTAMP(3)-INTERVAL 91 SECOND WHERE application_id=?", second.Id))
	check("EXPIRED")
	if err := s.run(hr, second, send); err != nil {
		t.Fatal(err)
	}
	if s.finish(second.Id, "old", &pb.AnalysisStatus{State: "FAILED"}) == nil {
		t.Fatal("old attempt overwrote retry")
	}
	got, err = s.GetAnalysis(hr, second)
	if err != nil || got.State != "SUCCEEDED" {
		t.Fatal("retry failed")
	}
	zero := fixture()
	s.Model = stub(func(context.Context, model.Input) (model.Response, error) {
		return model.Response{Content: `{"score":0,"highlights":[],"gaps":[],"questions":["Go?"]}`}, nil
	})
	if err := s.run(hr, zero, send); err != nil {
		t.Fatal(err)
	}
	var complete int
	must(sql.Raw("SELECT JSON_CONTAINS_PATH(result_json,'all','$.score','$.highlights','$.gaps','$.questions') FROM analyses WHERE application_id=?", zero.Id).Scan(&complete))
	if complete != 1 {
		t.Fatal("persist all four keys even for zero and empty arrays")
	}
}
