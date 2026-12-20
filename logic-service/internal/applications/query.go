package applications

import (
	"context"
	"encoding/json"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"

	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/resume"
)

// Keep contacts and free text out of paginated results.
const summaryColumns = `id,job_id,status,created_at,
job_snapshot->>'$.title' AS title,job_snapshot->>'$.city' AS city,
resume_snapshot->>'$.fields.name' AS name,resume_snapshot->>'$.fields.school' AS school,
resume_snapshot->>'$.fields.major' AS major,resume_snapshot->>'$.filename' AS filename`

func list(q *gorm.DB, in *pb.ListRequest) (*pb.ApplicationList, error) {
	if in == nil || in.Page < 1 || in.Page > 1000000 || in.PageSize < 1 || in.PageSize > 100 {
		return nil, status.Error(codes.InvalidArgument, "invalid page")
	}
	if len(in.Q) > 400 || (in.Status != "" && in.Status != "SUBMITTED" && in.Status != "VIEWED") {
		return nil, status.Error(codes.InvalidArgument, "invalid application filter")
	}
	if in.Q != "" {
		q = q.Where("LOCATE(?, resume_snapshot->>'$.fields.name')>0", in.Q)
	}
	if in.Status != "" {
		q = q.Where("status=?", in.Status)
	}
	out := &pb.ApplicationList{}
	var counts struct{ Total, Viewed int64 }
	if err := q.Session(&gorm.Session{}).Select("COUNT(*) AS total,COUNT(CASE WHEN status='VIEWED' THEN 1 END) AS viewed").Scan(&counts).Error; err != nil {
		return nil, failure(err)
	}
	out.Total, out.Viewed = counts.Total, counts.Viewed
	var rows []struct {
		ID, JobID                                          uint64
		Title, City, Name, School, Major, Filename, Status string
		CreatedAt                                          time.Time
	}
	err := q.Select(summaryColumns).Order("created_at DESC,id DESC").Offset(int((in.Page - 1) * in.PageSize)).Limit(int(in.PageSize)).Find(&rows).Error
	if err != nil {
		return nil, failure(err)
	}
	for _, r := range rows {
		out.Items = append(out.Items, &pb.ApplicationSummary{Id: r.ID, JobId: r.JobID, Title: r.Title, City: r.City, Name: r.Name, School: r.School, Major: r.Major, Filename: r.Filename, Status: r.Status, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339)})
	}
	return out, nil
}

func (s *Service) ListMyApplications(ctx context.Context, in *pb.ListRequest) (*pb.ApplicationList, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	return list(s.DB.WithContext(ctx).Model(&Application{}).Where("student_id=?", who.ID), in)
}

func (s *Service) ListApplications(ctx context.Context, in *pb.ApplicationsRequest) (*pb.ApplicationList, error) {
	who, err := auth.Actor(ctx, token.HR)
	if err != nil {
		return nil, err
	}
	db := s.DB.WithContext(ctx)
	if in.AllJobs && in.JobId == 0 {
		owned := db.Table("jobs").Select("id").Where("hr_id=?", who.ID)
		return list(db.Model(&Application{}).Where("job_id IN (?)", owned), in.Paging)
	}
	var job struct{ Title string }
	if err := db.Table("jobs").Select("title").Where("id=? AND hr_id=?", in.JobId, who.ID).Take(&job).Error; err != nil {
		return nil, failure(err)
	}
	out, err := list(db.Model(&Application{}).Where("job_id=?", in.JobId), in.Paging)
	if err != nil {
		return nil, err
	}
	out.JobTitle = job.Title
	return out, nil
}

// ForHR is shared by detail, attachment and analysis. It does not change read status.
func ForHR(ctx context.Context, db *gorm.DB, in *pb.ApplicationRef) (*Application, error) {
	who, err := auth.Actor(ctx, token.HR)
	if err != nil {
		return nil, err
	}
	var row Application
	err = db.WithContext(ctx).Table("applications AS a").Select("a.*").Joins("JOIN jobs j ON j.id=a.job_id").
		Where("j.hr_id=? AND a.job_id=? AND a.id=?", who.ID, in.JobId, in.Id).Take(&row).Error
	if err != nil {
		return nil, failure(err)
	}
	return &row, nil
}

// Detail decodes the immutable snapshots without changing read status.
func Detail(row *Application) (*pb.ApplicationDetail, error) {
	out := &pb.ApplicationDetail{Id: row.ID, CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339), Status: row.Status}
	if json.Unmarshal([]byte(row.JobSnapshot), &out.Job) != nil || out.Job.GetId() != row.JobID ||
		json.Unmarshal([]byte(row.ResumeSnapshot), &out.Resume) != nil || out.Resume.GetFields() == nil {
		return nil, status.Error(codes.Internal, "invalid snapshot")
	}
	return out, nil
}
func (s *Service) GetMyApplication(ctx context.Context, in *pb.ApplicationID) (*pb.ApplicationDetail, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	var row Application
	err = s.DB.WithContext(ctx).Where("id=? AND student_id=?", in.Id, who.ID).Take(&row).Error
	if err != nil {
		return nil, failure(err)
	}
	return Detail(&row)
}
func (s *Service) GetApplication(ctx context.Context, in *pb.ApplicationRef) (*pb.ApplicationDetail, error) {
	row, err := ForHR(ctx, s.DB, in)
	if err != nil {
		return nil, err
	}
	out, err := Detail(row)
	if err != nil {
		return nil, err
	}
	if row.Status == "SUBMITTED" {
		err = s.DB.WithContext(ctx).Model(row).Where("status='SUBMITTED'").Update("status", "VIEWED").Error
		if err != nil {
			return nil, failure(err)
		}
		out.Status = "VIEWED"
	}
	return out, nil
}
func (s *Service) DownloadApplication(in *pb.ApplicationRef, stream grpc.ServerStreamingServer[pb.FileChunk]) error {
	row, err := ForHR(stream.Context(), s.DB, in)
	if err != nil {
		return err
	}
	return resume.SendOriginal(s.Store, row.FileKey, stream)
}
