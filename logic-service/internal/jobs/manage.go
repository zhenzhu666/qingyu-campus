package jobs

import (
	"context"
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
	"jobportal/logic-service/internal/auth"
	"strings"
	"unicode/utf8"
)

func rpcErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return status.Error(codes.NotFound, "job not found")
	}
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return status.Error(codes.FailedPrecondition, "job in use")
	}
	return status.Error(codes.Unavailable, "database unavailable")
}
func validate(j *Job) error {
	for field, max := range map[*string]int{&j.Title: 100, &j.City: 40, &j.Description: 5000, &j.Requirements: 5000} {
		*field = strings.TrimSpace(*field)
		if *field == "" || utf8.RuneCountInString(*field) > max {
			return status.Error(codes.InvalidArgument, "invalid job field")
		}
	}
	return nil
}

func (s *Service) CreateJob(ctx context.Context, in *pb.CreateJobRequest) (*pb.Job, error) {
	who, err := auth.Actor(ctx, token.HR)
	if err != nil {
		return nil, err
	}
	j := Job{HRID: who.ID, Title: in.Title, City: in.City, Description: in.Description, Requirements: in.Requirements, Status: "DRAFT"}
	if err := validate(&j); err != nil {
		return nil, err
	}
	if err := s.DB.WithContext(ctx).Create(&j).Error; err != nil {
		return nil, rpcErr(err)
	}
	return j.Proto(), nil
}
func applyPatch(j *Job, in *pb.UpdateJobRequest) error {
	if in.Title == nil && in.City == nil && in.Description == nil && in.Requirements == nil && in.Status == nil {
		return status.Error(codes.InvalidArgument, "empty patch")
	}
	if in.Title != nil {
		j.Title = *in.Title
	}
	if in.City != nil {
		j.City = *in.City
	}
	if in.Description != nil {
		j.Description = *in.Description
	}
	if in.Requirements != nil {
		j.Requirements = *in.Requirements
	}
	if in.Status != nil {
		to := in.GetStatus()
		if !(to == "OPEN" && (j.Status == "DRAFT" || j.Status == "CLOSED") || to == "CLOSED" && j.Status == "OPEN") {
			return status.Error(codes.FailedPrecondition, "invalid transition")
		}
		j.Status = to
	}
	return validate(j)
}

// Lock and check ownership together. Another HR cannot distinguish hidden jobs from missing IDs.
func (s *Service) change(ctx context.Context, id uint64, fn func(*gorm.DB, *Job) error) error {
	who, err := auth.Actor(ctx, token.HR)
	if err != nil {
		return err
	}
	return rpcErr(s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var j Job
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND hr_id = ?", id, who.ID).First(&j).Error
		if err != nil {
			return err
		}
		return fn(tx, &j)
	}))
}
func (s *Service) UpdateJob(ctx context.Context, in *pb.UpdateJobRequest) (*pb.Job, error) {
	var out *pb.Job
	err := s.change(ctx, in.Id, func(tx *gorm.DB, j *Job) error {
		if err := applyPatch(j, in); err != nil {
			return err
		}
		if err := tx.Model(j).Select("Title", "City", "Description", "Requirements", "Status", "UpdatedAt").Updates(j).Error; err != nil {
			return err
		}
		out = j.Proto()
		return nil
	})
	return out, err
}
func (s *Service) DeleteJob(ctx context.Context, in *pb.JobID) (*pb.Empty, error) {
	err := s.change(ctx, in.Id, func(tx *gorm.DB, j *Job) error {
		var n int64
		if err := tx.Table("applications").Where("job_id=?", j.ID).Limit(1).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return status.Error(codes.FailedPrecondition, "job in use")
		}
		return tx.Delete(j).Error
	})
	return &pb.Empty{}, err
}
