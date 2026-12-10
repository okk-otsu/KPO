package model

import (
	"errors"
	"time"
)

var ErrSubmissionNotFound = errors.New("submission not found")

// Submission описывает загруженную работу. Содержимое файла хранится в S3.
type Submission struct {
	StudentID    string
	AssignmentID string
	ID           string
	FileName     string
	ObjectKey    string
	UploadedAt   time.Time
}
