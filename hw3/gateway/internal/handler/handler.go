package handler

import (
	"context"
	"encoding/json"
	"errors"
	"gateway/internal/client"
	"html/template"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	Client    *client.Client
	Templates *template.Template
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, err error) {
	log.Printf("gateway: %v", err)
	status, msg := 502, "Не удалось получить корректный ответ сервиса."
	var e *client.Error
	if errors.As(err, &e) {
		status, msg = e.Status, e.Message
	}
	write(w, status, map[string]string{"error": msg})
}
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
	defer cancel()
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	// Сначала проверяем лимит, чтобы при слишком большом запросе не создавать сдачу.
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		status := 400
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			status = 413
		}
		write(w, status, map[string]string{"error": "Ожидается multipart-запрос до 32 MiB."})
		return
	}
	defer r.MultipartForm.RemoveAll()
	// ParseMultipartForm прочитал Body; собираем новый multipart из разобранных полей.
	h.uploadParsed(ctx, w, r)
}
func (h *Handler) Proxy(service string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := h.Client.Do(r.Context(), service, r.Method, r.URL.EscapedPath(), r.Header.Get("Content-Type"), r.Body)
		if err != nil {
			failure(w, err)
			return
		}
		defer resp.Body.Close()
		for _, key := range []string{"Content-Type", "Content-Disposition"} {
			if v := resp.Header.Get(key); v != "" {
				w.Header().Set(key, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, err = io.Copy(w, resp.Body); err != nil {
			log.Print(err)
		}
	}
}
func (h *Handler) Page(w http.ResponseWriter, r *http.Request) {
	var value any
	page := "home"
	var err error
	if strings.HasPrefix(r.URL.Path, "/ui/reports/") {
		page = "report"
		err = h.Client.JSON(r.Context(), "analysis", "GET", "/reports/"+client.ID(r.PathValue("id")), &value)
	}
	if r.URL.Path == "/ui/assignments" {
		page = "summary"
		id := strings.TrimSpace(r.URL.Query().Get("assignment_id"))
		if id != "" {
			err = h.Client.JSON(r.Context(), "analysis", "GET", "/assignments/"+client.ID(id)+"/reports", &value)
		}
	}
	if err != nil {
		failure(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err = h.Templates.ExecuteTemplate(w, page, value); err != nil {
		log.Print(err)
	}
}
