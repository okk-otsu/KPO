CREATE TABLE IF NOT EXISTS reports (
 submission_id TEXT PRIMARY KEY,
 assignment_id TEXT NOT NULL,
 report JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS reports_assignment_idx ON reports(assignment_id);
