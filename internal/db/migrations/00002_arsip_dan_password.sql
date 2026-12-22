-- +goose Up
ALTER TABLE kelas ADD COLUMN diarsipkan BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE pengguna ADD COLUMN password_diubah TIMESTAMPTZ;

-- +goose Down
ALTER TABLE pengguna DROP COLUMN password_diubah;
ALTER TABLE kelas DROP COLUMN diarsipkan;
