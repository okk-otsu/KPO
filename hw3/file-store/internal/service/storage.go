package service

import (
	"context"
	"io"
)

// FileStorage хранит содержимое файлов по ключу объекта.
type FileStorage interface {
	Upload(ctx context.Context, key string, content io.Reader, size int64) error
	// Вызывающий код должен закрыть полученный поток после чтения.
	Download(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}
