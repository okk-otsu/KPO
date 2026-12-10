package postgres

import (
	"context"
	"errors"
	"fmt"

	"file-store/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SubmissionRepository struct {
	db *pgxpool.Pool
}

func NewSubmissionRepository(db *pgxpool.Pool) *SubmissionRepository {
	return &SubmissionRepository{db: db}
}

func (r *SubmissionRepository) Save(ctx context.Context, submission model.Submission) error {
	query := `
		INSERT INTO submissions (id, student_id, assignment_id, file_name, object_key, uploaded_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.db.Exec(ctx, query,
		submission.ID, submission.StudentID, submission.AssignmentID, submission.FileName, submission.ObjectKey, submission.UploadedAt,
	)

	if err != nil {
		return fmt.Errorf("insert submission: %w", err)
	}
	return nil
}

func (r *SubmissionRepository) GetByID(ctx context.Context, id string) (model.Submission, error) {
	query := `
		SELECT id, student_id, assignment_id, file_name, object_key, uploaded_at
		FROM submissions WHERE id = $1
	`

	var submission model.Submission
	err := r.db.QueryRow(ctx, query, id).Scan(
		&submission.ID,
		&submission.StudentID,
		&submission.AssignmentID,
		&submission.FileName,
		&submission.ObjectKey,
		&submission.UploadedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Submission{}, model.ErrSubmissionNotFound
	}

	if err != nil {
		return model.Submission{}, fmt.Errorf("get submission: %w", err)
	}

	return submission, nil
}

func (r *SubmissionRepository) List(ctx context.Context) ([]model.Submission, error) {
	query := `
		SELECT id, student_id, assignment_id, file_name, object_key, uploaded_at
		FROM submissions
		ORDER BY uploaded_at
		DESC, id
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list submissions: %w", err)
	}
	defer rows.Close()

	submissions := make([]model.Submission, 0)
	for rows.Next() {
		var submission model.Submission
		if err := rows.Scan(
			&submission.ID,
			&submission.StudentID,
			&submission.AssignmentID,
			&submission.FileName,
			&submission.ObjectKey,
			&submission.UploadedAt,
		); err != nil {
			return nil, fmt.Errorf("scan submission: %w", err)
		}

		submissions = append(submissions, submission)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read submissions: %w", err)
	}

	return submissions, nil
}
