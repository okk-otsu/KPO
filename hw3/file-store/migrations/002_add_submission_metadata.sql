-- У старых сдач студент и задание неизвестны: сохраняем пустые строки.
-- DEFAULT нужен только для переноса существующих записей.
BEGIN;
ALTER TABLE submissions
    ADD COLUMN IF NOT EXISTS student_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS assignment_id TEXT NOT NULL DEFAULT '';
ALTER TABLE submissions
    ALTER COLUMN student_id DROP DEFAULT,
    ALTER COLUMN assignment_id DROP DEFAULT;
COMMIT;
