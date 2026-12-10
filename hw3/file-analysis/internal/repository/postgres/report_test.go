package postgres

import (
	"context"
	"file-analysis/internal/model"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
	"time"
)

func TestRepositoryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := fmt.Sprintf("test_reports_%d", time.Now().UnixNano())
	if _, err = db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	isolated, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer isolated.Close()
	migration, err := os.ReadFile("../../../migrations/001_create_reports.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: isolated}
	v := model.Report{SubmissionID: "s1", AssignmentID: "a1", StudentID: "student", Success: true, Status: "passed", Details: []string{"ok"}, CreatedAt: time.Now().UTC()}
	if err = repo.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, "s1")
	if err != nil || !got.Success || got.Details[0] != "ok" {
		t.Fatalf("%+v %v", got, err)
	}
	v.Success = false
	v.Status = "failed"
	if err = repo.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.List(ctx, "a1")
	if err != nil || len(rows) != 1 || rows[0].Success {
		t.Fatalf("%+v %v", rows, err)
	}
	rows, err = repo.List(ctx, "other")
	if err != nil || len(rows) != 0 || rows == nil {
		t.Fatalf("%+v %v", rows, err)
	}
	if _, err = repo.Get(ctx, "missing"); err != ErrNotFound {
		t.Fatal(err)
	}
}
