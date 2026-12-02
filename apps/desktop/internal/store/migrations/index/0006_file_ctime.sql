-- +goose Up
-- Creation time of a file (nanoseconds since the epoch): the birth time where the platform has one,
-- kept at its smallest value seen (an atomic save replaces the file and so its birth time), else the
-- modification time. It feeds file.ctime of the bases. NULL until the file is indexed again (the
-- modification time stands in); the index is derived data, so no backfill is needed.
ALTER TABLE files ADD COLUMN ctime_ns INTEGER;

-- +goose Down
ALTER TABLE files DROP COLUMN ctime_ns;
