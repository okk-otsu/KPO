package model

import "time"

type Submission struct {
	ID           string `json:"id"`
	StudentID    string `json:"student_id"`
	AssignmentID string `json:"assignment_id"`
	FileName     string `json:"file_name"`
}

type Report struct {
	SubmissionID string    `json:"submission_id"`
	StudentID    string    `json:"student_id"`
	AssignmentID string    `json:"assignment_id"`
	Status       string    `json:"status"`
	Success      bool      `json:"success"`
	Details      []string  `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
}

type Summary struct {
	AssignmentID string   `json:"assignment_id"`
	Total        int      `json:"total"`
	Passed       int      `json:"passed"`
	Failed       int      `json:"failed"`
	Reports      []Report `json:"reports"`
}
