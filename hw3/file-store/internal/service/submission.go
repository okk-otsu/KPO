package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"file-store/internal/model"
)

type SubmissionService struct {
	repository SubmissionRepository
	storage    FileStorage
}

func NewSubmissionService(repository SubmissionRepository, storage FileStorage) *SubmissionService {
	return &SubmissionService{
		repository: repository,
		storage:    storage,
	}
}

func (s *SubmissionService) List(ctx context.Context) ([]model.Submission, error) {
	return s.repository.List(ctx)
}

func (s *SubmissionService) GetByID(ctx context.Context, id string) (model.Submission, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *SubmissionService) Download(ctx context.Context, id string) (model.Submission, io.ReadCloser, error) {
	submission, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return model.Submission{}, nil, err
	}
	content, err := s.storage.Download(ctx, submission.ObjectKey)
	if err != nil {
		return model.Submission{}, nil, fmt.Errorf("download file: %w", err)
	}
	return submission, content, nil
}

func (s *SubmissionService) Upload(ctx context.Context, studentID, assignmentID, fileName string, content io.Reader, size int64) (model.Submission, error) {
	submission, err := newSubmission(studentID, assignmentID, fileName)
	if err != nil {
		return model.Submission{}, err
	}

	// Сначала сохраняем содержимое файла в S3.
	// При ошибке выходим, не создавая запись о работе в БД.
	if err := s.storage.Upload(ctx, submission.ObjectKey, content, size); err != nil {
		return model.Submission{}, fmt.Errorf("upload file: %w", err)
	}

	// Файл уже загружен. Теперь сохраняем его метаданные в БД.
	// При ошибке (в том числе из-за отмены запроса) пытаемся убрать файл из S3.
	if err := s.repository.Save(ctx, submission); err != nil {
		saveErr := fmt.Errorf("save submission: %w", err)

		if deleteErr := s.cleanupFile(ctx, submission.ObjectKey); deleteErr != nil {
			return model.Submission{}, errors.Join(
				saveErr,
				fmt.Errorf("delete uploaded file: %w", deleteErr),
			)
		}
		return model.Submission{}, saveErr
	}

	return submission, nil
}

func newSubmission(studentID, assignmentID, fileName string) (model.Submission, error) {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return model.Submission{}, fmt.Errorf("generate submission ID: %w", err)
	}

	id := hex.EncodeToString(randomBytes[:])
	return model.Submission{
		ID:           id,
		StudentID:    studentID,
		AssignmentID: assignmentID,
		FileName:     fileName,
		ObjectKey:    "submissions/" + id,
		// PostgreSQL хранит timestamp с точностью до микросекунд.
		UploadedAt: time.Now().UTC().Truncate(time.Microsecond),
	}, nil
}

func (s *SubmissionService) cleanupFile(ctx context.Context, key string) error {
	// Удаление должно работать и после отмены исходного запроса.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	return s.storage.Delete(cleanupCtx, key)
}
