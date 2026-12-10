package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"file-store/internal/model"
	"file-store/internal/service"
)

type memoryRepository struct{ submission model.Submission }

func (r *memoryRepository) Save(_ context.Context, s model.Submission) error {
	r.submission = s
	return nil
}
func (r *memoryRepository) GetByID(context.Context, string) (model.Submission, error) {
	return r.submission, nil
}
func (r *memoryRepository) List(context.Context) ([]model.Submission, error) {
	return []model.Submission{r.submission}, nil
}

type memoryStorage struct{ uploads int }

func (s *memoryStorage) Upload(context.Context, string, io.Reader, int64) error {
	s.uploads++
	return nil
}
func (*memoryStorage) Download(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}
func (*memoryStorage) Delete(context.Context, string) error { return nil }

func TestSubmissionMetadata(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields map[string]string
		status int
	}{
		{"valid", map[string]string{"student_id": " student-1 ", "assignment_id": " hw-1 "}, 201},
		{"missing student", map[string]string{"assignment_id": "hw-1"}, 400},
		{"missing assignment", map[string]string{"student_id": "student-1"}, 400},
		{"blank student", map[string]string{"student_id": "   ", "assignment_id": "hw-1"}, 400},
		{"blank assignment", map[string]string{"student_id": "student-1", "assignment_id": " \t "}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository := &memoryRepository{}
			storage := &memoryStorage{}
			h := NewSubmissionHandler(service.NewSubmissionService(repository, storage))
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			for key, value := range tc.fields {
				if err := form.WriteField(key, value); err != nil {
					t.Fatal(err)
				}
			}
			file, err := form.CreateFormFile("file", "project.zip")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte("source")); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			// Query-параметры не должны подменять отсутствующие поля multipart.
			request := httptest.NewRequest("POST", "/submissions?student_id=query&assignment_id=query", &body)
			request.Header.Set("Content-Type", form.FormDataContentType())
			response := httptest.NewRecorder()
			h.Upload(response, request)
			if response.Code != tc.status {
				t.Fatalf("status %d: %s", response.Code, response.Body.String())
			}
			if tc.status == 400 {
				if storage.uploads != 0 {
					t.Fatal("invalid metadata reached storage")
				}
				return
			}
			if repository.submission.StudentID != "student-1" || repository.submission.AssignmentID != "hw-1" {
				t.Fatalf("saved metadata: %+v", repository.submission)
			}
			check := func(response *httptest.ResponseRecorder, list bool) {
				t.Helper()
				var item submissionResponse
				if list {
					var items []submissionResponse
					if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
						t.Fatal(err)
					}
					if len(items) != 1 {
						t.Fatalf("items: %v", items)
					}
					item = items[0]
				} else if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil {
					t.Fatal(err)
				}
				if item.StudentID != "student-1" || item.AssignmentID != "hw-1" {
					t.Fatalf("response metadata: %+v", item)
				}
			}
			check(response, false)
			get := httptest.NewRecorder()
			request = httptest.NewRequest("GET", "/submissions/id", nil)
			request.SetPathValue("id", repository.submission.ID)
			h.GetByID(get, request)
			check(get, false)
			list := httptest.NewRecorder()
			h.List(list, httptest.NewRequest("GET", "/submissions", nil))
			check(list, true)
		})
	}
}
