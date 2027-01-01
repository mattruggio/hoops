-- +goose Up
CREATE TABLE contact_messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    email text NOT NULL,
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Staff read contact messages. There is no page for granting it:
-- UPDATE users SET staff = true WHERE lower(username) = '...';
ALTER TABLE users ADD COLUMN staff boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE users DROP COLUMN staff;
DROP TABLE contact_messages;
