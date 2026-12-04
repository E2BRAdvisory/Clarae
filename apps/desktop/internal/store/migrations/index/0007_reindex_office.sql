-- +goose Up
-- Spreadsheets, documents, presentations and CAD drawings are now indexed by their text
-- (ADR-0074 §9). One already in the table was stored as a plain attachment, and the full pass
-- skips a file whose mtime and size did not change, so its row is made to look stale (mtime and
-- hash that match nothing) and the next pass reads it again. The pass restores both.
UPDATE files SET mtime_ns = 0, hash = ''
WHERE kind = 'other'
  AND (lower(path) LIKE '%.xlsx' OR lower(path) LIKE '%.docx' OR lower(path) LIKE '%.pptx' OR lower(path) LIKE '%.dxf');

-- +goose Down
-- Nothing to undo: the rows are rebuilt from the files.
SELECT 1;
