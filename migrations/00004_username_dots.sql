-- +goose Up
-- v1 usernames may contain dots and dashes; allow them so imported accounts
-- keep their names.
ALTER TABLE users DROP CONSTRAINT users_username_format;
ALTER TABLE users ADD CONSTRAINT users_username_format CHECK (username ~ '^[A-Za-z0-9_.-]{3,30}$');

-- +goose Down
ALTER TABLE users DROP CONSTRAINT users_username_format;
ALTER TABLE users ADD CONSTRAINT users_username_format CHECK (username ~ '^[A-Za-z0-9_]{3,30}$');
