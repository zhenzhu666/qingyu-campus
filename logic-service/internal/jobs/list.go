package jobs

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"time"
)

type Service struct {
	pb.UnimplementedJobsServer
	DB *gorm.DB
}
type Job struct {
	ID                                             uint64
	HRID                                           uint64 `gorm:"column:hr_id"`
	Title, City, Description, Requirements, Status string
	CreatedAt, UpdatedAt                           time.Time
	Applied                                        bool  `gorm:"->"`
	ApplicationCount                               int64 `gorm:"->"`
}

func (j Job) Proto() *pb.Job {
	return &pb.Job{Id: j.ID, Applied: j.Applied, ApplicationCount: j.ApplicationCount, Title: j.Title, City: j.City, Description: j.Description, Requirements: j.Requirements,
		Status: j.Status, CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: j.UpdatedAt.UTC().Format(time.RFC3339)}
}
func (s *Service) ListOpenJobs(ctx context.Context, in *pb.ListRequest) (*pb.JobList, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	return list(s.DB.WithContext(ctx).Where("status = ?", "OPEN"), in, who.ID)
}

const studentCols = "jobs.*, EXISTS(SELECT 1 FROM applications a WHERE a.job_id=jobs.id AND a.student_id=?) AS applied"

func list(query *gorm.DB, in *pb.ListRequest, studentID uint64) (*pb.JobList, error) {
	if in.Page < 1 || in.Page > 1000000 || in.PageSize < 1 || in.PageSize > 100 {
		return nil, status.Error(codes.InvalidArgument, "invalid pagination")
	}
	query = query.Model(&Job{})
	out := &pb.JobList{}
	if err := overview(query, studentID != 0, out); err != nil {
		return nil, err
	}
	query, err := filter(query, in, studentID != 0)
	if err != nil {
		return nil, err
	}
	var rows []Job
	if err := query.Session(&gorm.Session{}).Count(&out.Total).Error; err != nil {
		return nil, status.Error(codes.Unavailable, "database unavailable")
	}
	if studentID != 0 {
		query = query.Select(studentCols, studentID)
	} else {
		query = query.Select("jobs.*, (SELECT COUNT(*) FROM applications a WHERE a.job_id=jobs.id) AS application_count")
	}
	if err := query.Limit(int(in.PageSize)).Offset(int((in.Page - 1) * in.PageSize)).Find(&rows).Error; err != nil {
		return nil, status.Error(codes.Unavailable, "database unavailable")
	}
	for _, j := range rows {
		out.Items = append(out.Items, j.Proto())
	}
	return out, nil
}
func (s *Service) ListMyJobs(ctx context.Context, in *pb.ListRequest) (*pb.JobList, error) {
	who, err := auth.Actor(ctx, token.HR)
	if err != nil {
		return nil, err
	}
	return list(s.DB.WithContext(ctx).Where("hr_id = ?", who.ID), in, 0)
}
func (s *Service) GetOpenJob(ctx context.Context, in *pb.JobID) (*pb.Job, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	var job Job
	err = s.DB.WithContext(ctx).Select(studentCols, who.ID).Where("id = ? AND status = 'OPEN'", in.Id).First(&job).Error
	if err != nil {
		return nil, rpcErr(err)
	}
	return job.Proto(), nil
}
