package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"gateway/internal/client"
	"io"
	"mime/multipart"
	"net/http"
)

func (h *Handler) uploadParsed(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, key := range []string{"student_id", "assignment_id"} {
		// Метаданные берём только из тела: query-параметры не должны подменять форму.
		form.WriteField(key, r.PostFormValue(key))
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		write(w, 400, map[string]string{"error": "Поле file обязательно."})
		return
	}
	defer file.Close()
	part, err := form.CreateFormFile("file", header.Filename)
	if err != nil {
		failure(w, err)
		return
	}
	if _, err = io.Copy(part, file); err != nil {
		failure(w, err)
		return
	}
	if err = form.Close(); err != nil {
		failure(w, err)
		return
	}
	resp, err := h.Client.Do(ctx, "store", "POST", "/submissions", form.FormDataContentType(), &body)
	if err != nil {
		failure(w, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
		return
	}
	var submission struct {
		ID string `json:"id"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&submission); err != nil || submission.ID == "" {
		write(w, 502, map[string]string{"error": "Store вернул некорректные метаданные."})
		return
	}
	var report any
	err = h.Client.JSON(ctx, "analysis", "POST", "/submissions/"+client.ID(submission.ID)+"/analyze", &report)
	if err != nil {
		// Файл уже сохранён: возвращаем ID для повторного анализа без новой загрузки.
		write(w, 502, map[string]any{"error": err.Error(), "submission_id": submission.ID, "retry_url": "/submissions/" + client.ID(submission.ID) + "/analyze"})
		return
	}
	if r.URL.Query().Get("view") == "html" {
		http.Redirect(w, r, "/ui/reports/"+client.ID(submission.ID), http.StatusSeeOther)
		return
	}
	write(w, 201, map[string]any{"submission_id": submission.ID, "report": report})
}
