-- +goose Up
CREATE TABLE attachments (
    id text PRIMARY KEY,
    owner_id text NOT NULL,
    name text NOT NULL,
    size bigint NOT NULL CHECK(size BETWEEN 0 AND 5000000000),
    mime text NOT NULL DEFAULT '',
    complete boolean NOT NULL DEFAULT false,
    touched_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attachments_expiry ON attachments(touched_at) WHERE NOT complete;
CREATE TABLE attachment_chunks (
    file_id text NOT NULL REFERENCES attachments(id) ON DELETE CASCADE,
    part integer NOT NULL CHECK(part >= 0),
    digest text NOT NULL,
    content bytea NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 1048576),
    PRIMARY KEY(file_id,part)
);
CREATE TABLE external_sources (
    slug text PRIMARY KEY,
    format text NOT NULL CHECK(format IN ('json','csv')),
    url text NOT NULL DEFAULT '',
    file_id text REFERENCES attachments(id),
    data_path text NOT NULL DEFAULT '',
    CHECK((url='') = (file_id IS NOT NULL))
);

-- +goose Down
DROP TABLE external_sources, attachment_chunks, attachments;
