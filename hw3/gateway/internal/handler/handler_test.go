package handler

import (
	"bytes"
	"encoding/json"
	"gateway/internal/client"
	"html/template"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func uploadRequest() *http.Request {
	var b bytes.Buffer
	f := multipart.NewWriter(&b)
	f.WriteField("student_id", "s1")
	f.WriteField("assignment_id", "a1")
	p, _ := f.CreateFormFile("file", "work.zip")
	p.Write([]byte("zip"))
	f.Close()
	r := httptest.NewRequest("POST", "/submissions?student_id=wrong&assignment_id=wrong", &b)
	r.Header.Set("Content-Type", f.FormDataContentType())
	return r
}
func TestUploadAndAnalysisFailure(t *testing.T) {
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/submissions" {
			t.Error(r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		defer r.MultipartForm.RemoveAll()
		if r.PostFormValue("student_id") != "s1" || r.PostFormValue("assignment_id") != "a1" {
			t.Error("lost metadata")
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"id":"abc"}`))
	}))
	defer store.Close()
	analysis := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/submissions/abc/analyze" {
			t.Error("wrong analysis route")
		}
		w.Write([]byte(`{"success":true}`))
	}))
	defer analysis.Close()
	h := Handler{Client: &client.Client{StoreURL: store.URL, AnalysisURL: analysis.URL, HTTP: store.Client()}}
	w := httptest.NewRecorder()
	h.Upload(w, uploadRequest())
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	analysis.Close()
	w = httptest.NewRecorder()
	h.Upload(w, uploadRequest())
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
	var result map[string]any
	json.Unmarshal(w.Body.Bytes(), &result)
	if result["submission_id"] != "abc" || result["retry_url"] != "/submissions/abc/analyze" {
		t.Fatal(result)
	}
	store.Close()
	w = httptest.NewRecorder()
	h.Upload(w, uploadRequest())
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
}
func TestPagesEscapeContent(t *testing.T) {
	views, err := template.ParseFiles("../../web/templates/pages.html")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	err = views.ExecuteTemplate(&b, "report", map[string]any{"student_id": "<script>alert(1)</script>", "success": false, "details": []string{"<img>"}})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b.Bytes(), []byte("<script>")) || bytes.Contains(b.Bytes(), []byte("<img>")) {
		t.Fatal("unescaped HTML")
	}
}
