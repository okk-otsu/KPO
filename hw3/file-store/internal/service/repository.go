package service

import (
	"context"

	"file-store/internal/model"
)

// SubmissionRepository хранит метаданные загруженных работ.
type SubmissionRepository interface {
	Save(ctx context.Context, submission model.Submission) error
	GetByID(ctx context.Context, id string) (model.Submission, error)
	List(ctx context.Context) ([]model.Submission, error)
}
