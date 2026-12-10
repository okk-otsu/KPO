package handler

import (
	"context"
	"encoding/json"
	"errors"
	"file-analysis/internal/checker"
	"file-analysis/internal/client"
	"file-analysis/internal/model"
	"file-analysis/internal/repository/postgres"
	"log"
	"net/http"
	"time"
)

type Repository interface {
	Save(context.Context, model.Report) error
	Get(context.Context, string) (model.Report, error)
	List(context.Context, string) ([]model.Report, error)
}
type Store interface {
	Submission(context.Context, string) (model.Submission, error)
	File(context.Context, string) ([]byte, error)
}
type Handler struct {
	Repo  Repository
	Store Store
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, err error) {
	log.Printf("analysis: %v", err)
	status, msg := 500, "Не удалось сохранить или прочитать отчёт."
	var upstream client.UpstreamError
	switch {
	case errors.Is(err, postgres.ErrNotFound):
		status, msg = 404, "Отчёт ещё не создан."
	case errors.As(err, &upstream):
		status, msg = 502, "File Store не смог выдать файл."
		if upstream.Status == 404 {
			status, msg = 404, "Сдача не найдена."
		}
	case errors.Is(err, context.DeadlineExceeded):
		status, msg = 504, "Истекло время ожидания."
	}
	write(w, status, map[string]string{"error": msg})
}
func (h *Handler) Analyze(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	id := r.PathValue("id")
	s, err := h.Store.Submission(ctx, id)
	if err != nil {
		h.storeFail(w, err)
		return
	}
	b, err := h.Store.File(ctx, id)
	if err != nil {
		h.storeFail(w, err)
		return
	}
	ok, details := checker.Check(b)
	status := "failed"
	if ok {
		status = "passed"
	}
	report := model.Report{SubmissionID: s.ID, StudentID: s.StudentID, AssignmentID: s.AssignmentID, Status: status, Success: ok, Details: details, CreatedAt: time.Now().UTC()}
	if err = h.Repo.Save(ctx, report); err != nil {
		fail(w, err)
		return
	}
	write(w, 200, report)
}
func (h *Handler) storeFail(w http.ResponseWriter, err error) {
	var u client.UpstreamError
	if errors.As(err, &u) {
		fail(w, err)
		return
	}
	log.Printf("file-store: %v", err)
	status := 502
	if errors.Is(err, context.DeadlineExceeded) {
		status = 504
	}
	write(w, status, map[string]string{"error": "File Store недоступен или не ответил вовремя."})
}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	reports, err := h.Repo.List(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	s := model.Summary{AssignmentID: id, Reports: reports, Total: len(reports)}
	for _, v := range reports {
		if v.Success {
			s.Passed++
		} else {
			s.Failed++
		}
	}
	write(w, 200, s)
}
