package s3

import (
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

type FileStorage struct {
	client *minio.Client
	bucket string
}

// New создаёт клиент. Бакет должен быть создан до загрузки файлов.
func New(config Config) (*FileStorage, error) {
	if config.Bucket == "" {
		return nil, fmt.Errorf("S3 bucket is required")
	}
	client, err := minio.New(config.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKey, config.SecretKey, ""),
		Secure: config.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: %w", err)
	}
	return &FileStorage{client: client, bucket: config.Bucket}, nil
}

func (s *FileStorage) Upload(ctx context.Context, key string, content io.Reader, size int64) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, content, size, minio.PutObjectOptions{
		ContentType: "application/octet-stream",
	})
	if err != nil {
		return fmt.Errorf("upload S3 object: %w", err)
	}
	return nil
}

// Download возвращает поток, который вызывающий код должен закрыть.
func (s *FileStorage) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get S3 object: %w", err)
	}
	// GetObject выполняет запрос лениво. Stat позволяет сразу обнаружить
	// отсутствие файла или ошибку доступа, до возврата потока вызывающему коду.
	if _, err := object.Stat(); err != nil {
		object.Close()
		return nil, fmt.Errorf("stat S3 object: %w", err)
	}
	return object, nil
}

func (s *FileStorage) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete S3 object: %w", err)
	}
	return nil
}
