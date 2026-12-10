package client

import (
	"context"
	"encoding/json"
	"file-analysis/internal/model"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type UpstreamError struct{ Status int }

func (e UpstreamError) Error() string { return fmt.Sprintf("file-store returned %d", e.Status) }

type Store struct {
	BaseURL string
	HTTP    *http.Client
}

func (s *Store) get(ctx context.Context, id, suffix string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.BaseURL+"/submissions/"+url.PathEscape(id)+suffix, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, UpstreamError{resp.StatusCode}
	}
	return resp, nil
}
func (s *Store) Submission(ctx context.Context, id string) (model.Submission, error) {
	resp, err := s.get(ctx, id, "")
	if err != nil {
		return model.Submission{}, err
	}
	defer resp.Body.Close()
	var v model.Submission
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&v)
	return v, err
}
func (s *Store) File(ctx context.Context, id string) ([]byte, error) {
	resp, err := s.get(ctx, id, "/file")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
	if len(b) > 32<<20 {
		return nil, fmt.Errorf("artifact exceeds 32 MiB")
	}
	return b, err
}
