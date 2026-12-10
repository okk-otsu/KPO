package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"file-analysis/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("report not found")

type Repository struct{ DB *pgxpool.Pool }

func (r *Repository) Save(ctx context.Context, report model.Report) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = r.DB.Exec(ctx, `INSERT INTO reports(submission_id, assignment_id, report) VALUES($1,$2,$3) ON CONFLICT(submission_id) DO UPDATE SET assignment_id=EXCLUDED.assignment_id, report=EXCLUDED.report`, report.SubmissionID, report.AssignmentID, b)
	return err
}
func (r *Repository) Get(ctx context.Context, id string) (model.Report, error) {
	var b []byte
	var v model.Report
	err := r.DB.QueryRow(ctx, `SELECT report FROM reports WHERE submission_id=$1`, id).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(b, &v)
	return v, err
}
func (r *Repository) List(ctx context.Context, assignment string) ([]model.Report, error) {
	rows, err := r.DB.Query(ctx, `SELECT report FROM reports WHERE assignment_id=$1 ORDER BY report->>'created_at' DESC,submission_id`, assignment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Report, 0)
	for rows.Next() {
		var b []byte
		var v model.Report
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(b, &v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
