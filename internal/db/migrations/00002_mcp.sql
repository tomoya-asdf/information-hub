-- +goose Up
CREATE TABLE mcp_settings (
    id integer PRIMARY KEY CHECK (id = 1),
    enabled boolean NOT NULL DEFAULT false,
    max_items integer NOT NULL DEFAULT 50 CHECK (max_items BETWEEN 1 AND 100),
    disabled_tools text[] NOT NULL
);
INSERT INTO mcp_settings (id, disabled_tools) VALUES (1, ARRAY['hub_delete_record']);

CREATE TABLE mcp_tokens (
    id text PRIMARY KEY,
    label text NOT NULL,
    token_hash text NOT NULL UNIQUE,
    tools text[] NOT NULL,
    collections text[] NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE mcp_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    credential text NOT NULL,
    tool text NOT NULL,
    status integer NOT NULL
);

-- +goose Down
DROP TABLE mcp_log, mcp_tokens, mcp_settings;
