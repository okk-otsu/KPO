package handler

import (
	"bytes"
	"context"
	"errors"
	"file-analysis/internal/model"
	"file-analysis/internal/repository/postgres"
	"net/http/httptest"
	"testing"
)

type memoryRepo struct {
	reports map[string]model.Report
	fail    bool
}

func (m *memoryRepo) Save(_ context.Context, v model.Report) error {
	if m.fail {
		return errors.New("database offline")
	}
	m.reports[v.SubmissionID] = v
	return nil
}
func (m *memoryRepo) Get(_ context.Context, id string) (model.Report, error) {
	v, ok := m.reports[id]
	if !ok {
		return v, postgres.ErrNotFound
	}
	return v, nil
}
func (m *memoryRepo) List(_ context.Context, id string) ([]model.Report, error) {
	v := make([]model.Report, 0)
	for _, r := range m.reports {
		if r.AssignmentID == id {
			v = append(v, r)
		}
	}
	return v, nil
}

type fakeStore struct {
	data []byte
	fail bool
}

func (s *fakeStore) Submission(_ context.Context, id string) (model.Submission, error) {
	if s.fail {
		return model.Submission{}, errors.New("store offline")
	}
	return model.Submission{ID: id, StudentID: "s1", AssignmentID: "a1"}, nil
}
func (s *fakeStore) File(_ context.Context, id string) ([]byte, error) { return s.data, nil }
func TestAnalysisPersistsAndRetries(t *testing.T) {
	repo := &memoryRepo{reports: map[string]model.Report{}}
	store := &fakeStore{data: []byte("hello")}
	h := Handler{Repo: repo, Store: store}
	analyze := func() int {
		r := httptest.NewRequest("POST", "/submissions/id/analyze", nil)
		r.SetPathValue("id", "id")
		w := httptest.NewRecorder()
		h.Analyze(w, r)
		return w.Code
	}
	if code := analyze(); code != 200 {
		t.Fatal(code)
	}
	if !repo.reports["id"].Success {
		t.Fatal(repo.reports)
	}
	store.data = []byte{}
	if code := analyze(); code != 200 {
		t.Fatal(code)
	}
	if repo.reports["id"].Success || len(repo.reports) != 1 {
		t.Fatal("retry should replace report")
	}
	r := httptest.NewRequest("GET", "/assignments/a1/reports", nil)
	r.SetPathValue("id", "a1")
	w := httptest.NewRecorder()
	h.List(w, r)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"failed":1`)) {
		t.Fatal(w.Body)
	}
	repo.fail = true
	if code := analyze(); code != 500 {
		t.Fatal(code)
	}
	store.fail = true
	if code := analyze(); code != 502 {
		t.Fatal(code)
	}
	r = httptest.NewRequest("GET", "/reports/missing", nil)
	r.SetPathValue("id", "missing")
	w = httptest.NewRecorder()
	h.Get(w, r)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}
