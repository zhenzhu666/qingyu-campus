package resume

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/parser"
	"jobportal/logic-service/internal/storage"
)

type Service struct {
	pb.UnimplementedResumesServer
	DB    *gorm.DB
	Store storage.Store
}
type row struct {
	StudentID     uint64 `gorm:"primaryKey"`
	Revision      uint64
	DraftJSON     string `gorm:"column:draft_json"`
	DraftKey      string
	ConfirmedJSON string `gorm:"column:confirmed_json"`
	ConfirmedKey  string
}

var conflict = status.Error(codes.Aborted, "stale revision")
var unavailable = status.Error(codes.Unavailable, "database unavailable")

func fields(v *parser.Fields) *pb.ResumeFields {
	return &pb.ResumeFields{Name: v.Name, Phone: v.Phone, Email: v.Email, School: v.School, Major: v.Major, Education: v.Education, Skills: v.Skills, Projects: v.Projects}
}
func encode(v *pb.ResumeVersion) string {
	v.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	// ResumeVersion contains only text, repeated text and ResumeFields.
	data, _ := json.Marshal(v)
	return string(data)
}
func view(r *row) (*pb.DraftReply, error) {
	out := &pb.DraftReply{Revision: r.Revision}
	for _, v := range []struct {
		raw string
		dst **pb.ResumeVersion
	}{{r.DraftJSON, &out.Draft}, {r.ConfirmedJSON, &out.Confirmed}} {
		if v.raw != "" {
			if json.Unmarshal([]byte(v.raw), v.dst) != nil || (*v.dst).GetFields() == nil {
				return nil, status.Error(codes.Internal, "invalid stored resume")
			}
		}
	}
	return out, nil
}
func (s *Service) get(ctx context.Context, id uint64) (*row, error) {
	var r row
	err := s.DB.WithContext(ctx).Table("resumes").Where("student_id = ?", id).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &row{StudentID: id}, nil
	}
	if err != nil {
		return nil, unavailable
	}
	return &r, nil
}
func (s *Service) mine(ctx context.Context) (*row, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	return s.get(ctx, who.ID)
}

// A single conditional write keeps stale tabs and concurrent first uploads from winning twice.
func (s *Service) save(ctx context.Context, r *row) (*pb.DraftReply, error) {
	db := s.DB.WithContext(ctx)
	var result *gorm.DB
	if r.Revision == 0 {
		result = db.Exec("INSERT INTO resumes(student_id,revision,draft_json,draft_key) VALUES(?,1,?,?)", r.StudentID, r.DraftJSON, r.DraftKey)
	} else {
		result = db.Exec(`UPDATE resumes SET draft_json=NULLIF(?,''),draft_key=NULLIF(?,''),
   confirmed_json=NULLIF(?,''),confirmed_key=NULLIF(?,''),revision=revision+1
   WHERE student_id=? AND revision=?`, r.DraftJSON, r.DraftKey, r.ConfirmedJSON, r.ConfirmedKey, r.StudentID, r.Revision)
	}
	if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
		return nil, conflict
	}
	if result.Error != nil {
		return nil, unavailable
	}
	if result.RowsAffected != 1 {
		return nil, conflict
	}
	r.Revision++
	return view(r)
}

func (s *Service) GetResume(ctx context.Context, _ *pb.Empty) (*pb.DraftReply, error) {
	r, err := s.mine(ctx)
	if err != nil {
		return nil, err
	}
	return view(r)
}

var phone = regexp.MustCompile(`^\+?[0-9][0-9 ()-]{5,30}[0-9]$`)

func valid(f *pb.ResumeFields, confirm bool) bool {
	if f == nil {
		return false
	}
	for key, limit := range map[*string]int{&f.Name: 80, &f.Phone: 32, &f.Email: 254, &f.School: 160, &f.Major: 160, &f.Education: 4000, &f.Skills: 4000, &f.Projects: 8000} {
		*key = strings.TrimSpace(*key)
		if utf8.RuneCountInString(*key) > limit {
			return false
		}
	}
	if !confirm {
		return true
	}
	if f.Name == "" || (f.Email == "" && f.Phone == "") {
		return false
	}
	if f.Email != "" {
		addr, err := mail.ParseAddress(f.Email)
		if err != nil || addr.Address != f.Email {
			return false
		}
	}
	if f.Phone == "" {
		return true
	}
	digits := strings.NewReplacer(" ", "", "(", "", ")", "", "-", "", "+", "").Replace(f.Phone)
	return phone.MatchString(f.Phone) && len(digits) >= 7 && len(digits) <= 15
}
func (s *Service) SaveDraft(ctx context.Context, in *pb.DraftInput) (*pb.DraftReply, error) {
	r, err := s.mine(ctx)
	if err != nil {
		return nil, err
	}
	if r.Revision != in.Revision {
		return nil, conflict
	}
	old, err := view(r)
	if err != nil {
		return nil, err
	}
	base := old.Draft
	if base == nil {
		base = old.Confirmed
		r.DraftKey = r.ConfirmedKey
	}
	if base == nil {
		return nil, status.Error(codes.FailedPrecondition, "upload required")
	}
	if !valid(in.Fields, false) {
		return nil, status.Error(codes.InvalidArgument, "invalid fields")
	}
	r.DraftJSON = encode(&pb.ResumeVersion{Fields: in.Fields, Filename: base.Filename})
	return s.save(ctx, r)
}
func (s *Service) ConfirmResume(ctx context.Context, in *pb.Revision) (*pb.DraftReply, error) {
	r, err := s.mine(ctx)
	if err != nil {
		return nil, err
	}
	if r.Revision != in.Revision {
		return nil, conflict
	}
	old, err := view(r)
	if err != nil {
		return nil, err
	}
	if old.Draft == nil {
		return nil, status.Error(codes.FailedPrecondition, "draft required")
	}
	if !valid(old.Draft.Fields, true) {
		return nil, status.Error(codes.InvalidArgument, "invalid contact")
	}
	old.Draft.Warnings = nil
	r.ConfirmedJSON = encode(old.Draft)
	r.ConfirmedKey = r.DraftKey
	r.DraftKey, r.DraftJSON = "", ""
	return s.save(ctx, r)
}
