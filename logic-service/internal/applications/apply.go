// Package applications owns immutable application snapshots and their read status.
package applications

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/jobs"
	"jobportal/logic-service/internal/storage"
)

type Service struct {
	pb.UnimplementedApplicationsServer
	DB    *gorm.DB
	Store storage.Store
}

type Application struct {
	ID, JobID, StudentID                         uint64
	ResumeSnapshot, FileKey, JobSnapshot, Status string
	CreatedAt                                    time.Time
}

func failure(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return status.Error(codes.AlreadyExists, "already applied")
	default:
		return status.Error(codes.Unavailable, "database unavailable")
	}
}

func (s *Service) Apply(ctx context.Context, in *pb.ApplyRequest) (*pb.ApplicationID, error) {
	who, err := auth.Actor(ctx, token.Student)
	if err != nil {
		return nil, err
	}
	var row Application
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Job updates and deletion lock the same row. Always lock the job before the resume.
		lock := clause.Locking{Strength: "UPDATE"}
		var job jobs.Job
		if err := tx.Clauses(lock).First(&job, "id = ?", in.JobId).Error; err != nil {
			return err
		}
		if job.Status != "OPEN" {
			return status.Error(codes.FailedPrecondition, "job closed")
		}
		var cv struct {
			Revision      uint64
			ConfirmedJSON string `gorm:"column:confirmed_json"`
			ConfirmedKey  string
		}
		err := tx.Table("resumes").Select("revision,confirmed_json,confirmed_key").Clauses(lock).Where("student_id=?", who.ID).Take(&cv).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if cv.ConfirmedKey == "" || cv.ConfirmedJSON == "" {
			return status.Error(codes.FailedPrecondition, "confirm resume")
		}
		if in.Revision != nil && *in.Revision != cv.Revision {
			return status.Error(codes.Aborted, "resume changed")
		}
		snapshot, err := json.Marshal(job.Proto())
		if err != nil {
			return err
		}
		row = Application{JobID: job.ID, StudentID: who.ID, ResumeSnapshot: cv.ConfirmedJSON, FileKey: cv.ConfirmedKey, JobSnapshot: string(snapshot), Status: "SUBMITTED"}
		return tx.Create(&row).Error
	})
	if err != nil {
		return nil, failure(err)
	}
	return &pb.ApplicationID{Id: row.ID}, nil
}
