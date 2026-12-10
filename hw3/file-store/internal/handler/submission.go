package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"file-store/internal/model"
	"file-store/internal/service"
)

type SubmissionHandler struct {
	service *service.SubmissionService
}

type submissionResponse struct {
	ID           string    `json:"id"`
	StudentID    string    `json:"student_id"`
	AssignmentID string    `json:"assignment_id"`
	FileName     string    `json:"file_name"`
	UploadedAt   time.Time `json:"uploaded_at"`
}

func responseFor(s model.Submission) submissionResponse {
	return submissionResponse{ID: s.ID, StudentID: s.StudentID, AssignmentID: s.AssignmentID, FileName: s.FileName, UploadedAt: s.UploadedAt}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func readError(w http.ResponseWriter, err error) {
	if errors.Is(err, model.ErrSubmissionNotFound) {
		http.Error(w, "submission not found", http.StatusNotFound)
		return
	}
	log.Printf("read submission: %v", err)
	http.Error(w, "failed to read submission", http.StatusInternalServerError)
}

func (h *SubmissionHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	submissions, err := h.service.List(ctx)
	if err != nil {
		readError(w, err)
		return
	}
	response := make([]submissionResponse, 0, len(submissions))
	for _, submission := range submissions {
		response = append(response, responseFor(submission))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *SubmissionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	submission, err := h.service.GetByID(ctx, r.PathValue("id"))
	if err != nil {
		readError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, responseFor(submission))
}

func (h *SubmissionHandler) Download(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	submission, content, err := h.service.Download(ctx, r.PathValue("id"))
	if err != nil {
		readError(w, err)
		return
	}
	defer content.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": submission.FileName}))
	if _, err := io.Copy(w, content); err != nil {
		log.Printf("stream submission: %v", err)
	}
}

func NewSubmissionHandler(service *service.SubmissionService) *SubmissionHandler {
	return &SubmissionHandler{service: service}
}

func (h *SubmissionHandler) Upload(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()
	if !parseUploadForm(w, r) {
		return
	}
	studentID := strings.TrimSpace(r.PostFormValue("student_id"))
	assignmentID := strings.TrimSpace(r.PostFormValue("assignment_id"))
	if studentID == "" || assignmentID == "" {
		http.Error(w, "student_id and assignment_id are required", http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file field is required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	submission, err := h.service.Upload(ctx, studentID, assignmentID, header.Filename, file, header.Size)
	if err != nil {
		log.Printf("upload submission: %v", err)
		http.Error(w, "failed to upload submission", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, responseFor(submission))
}

func parseUploadForm(w http.ResponseWriter, r *http.Request) bool {
	// Лимит относится ко всему multipart-запросу, включая служебные поля.
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			http.Error(w, "request exceeds 32 MiB", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "expected multipart/form-data with a file field", http.StatusBadRequest)
		}
		return false
	}
	return true
}
