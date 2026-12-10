package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type Error struct {
	Service string
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type Client struct {
	StoreURL, AnalysisURL string
	HTTP                  *http.Client
}

func (c *Client) Do(ctx context.Context, service, method, path, contentType string, body io.Reader) (*http.Response, error) {
	base := c.StoreURL
	if service == "analysis" {
		base = c.AnalysisURL
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		status := 502
		if errors.Is(err, context.DeadlineExceeded) {
			status = 504
		}
		return nil, &Error{service, status, fmt.Sprintf("Сервис %s недоступен или не ответил вовремя.", service)}
	}
	return resp, nil
}
func (c *Client) JSON(ctx context.Context, service, method, path string, dest any) error {
	resp, err := c.Do(ctx, service, method, path, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return &Error{service, resp.StatusCode, fmt.Sprintf("Сервис %s вернул ошибку %d.", service, resp.StatusCode)}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dest)
}
func ID(id string) string { return url.PathEscape(id) }
