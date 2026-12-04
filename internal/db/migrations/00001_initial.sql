-- +goose Up
CREATE TABLE users (
    id text PRIMARY KEY,
    email text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiration ON sessions(expires_at);
CREATE TABLE api_keys (
    id text PRIMARY KEY,
    name text NOT NULL,
    token_hash text NOT NULL UNIQUE,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('editor', 'viewer')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE collections (
    slug text PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL,
    current_version integer NOT NULL CHECK (current_version > 0),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE schema_versions (
    collection text NOT NULL REFERENCES collections(slug) ON DELETE CASCADE,
    version integer NOT NULL,
    definition jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (collection, version)
);
ALTER TABLE collections ADD FOREIGN KEY (slug, current_version)
    REFERENCES schema_versions(collection, version) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE records (
    collection text NOT NULL,
    id text NOT NULL,
    version integer NOT NULL,
    revision integer NOT NULL DEFAULT 1,
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (collection, id),
    FOREIGN KEY (collection, version) REFERENCES schema_versions(collection, version) ON DELETE CASCADE
);
CREATE TABLE record_relations (
    source_collection text NOT NULL,
    source_id text NOT NULL,
    field text NOT NULL,
    target_collection text NOT NULL,
    target_id text NOT NULL,
    PRIMARY KEY (source_collection, source_id, field, target_collection, target_id),
    FOREIGN KEY (source_collection, source_id) REFERENCES records(collection, id) ON DELETE CASCADE,
    FOREIGN KEY (target_collection, target_id) REFERENCES records(collection, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX record_relation_target ON record_relations(target_collection, target_id);

CREATE TABLE resources (
    kind text NOT NULL CHECK (kind IN ('pages', 'queries', 'templates')),
    slug text NOT NULL,
    definition jsonb NOT NULL,
    PRIMARY KEY (kind, slug)
);
CREATE TABLE audit_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor text NOT NULL,
    action text NOT NULL,
    target text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE outbox (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    type text NOT NULL,
    collection text NOT NULL,
    record_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE webhooks (
    id text PRIMARY KEY,
    name text NOT NULL,
    url text NOT NULL,
    secret text NOT NULL,
    collection text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE webhook_deliveries (
    webhook_id text NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event_id bigint NOT NULL REFERENCES outbox(id) ON DELETE CASCADE,
    attempts integer NOT NULL DEFAULT 0,
    next_attempt timestamptz NOT NULL DEFAULT now(),
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'delivered', 'failed')),
    last_error text NOT NULL DEFAULT '',
    PRIMARY KEY (webhook_id, event_id)
);
CREATE INDEX pending_webhook_deliveries ON webhook_deliveries(next_attempt) WHERE state = 'pending';
CREATE TABLE integration_settings (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    n8n_url text NOT NULL
);

-- +goose Down
DROP TABLE integration_settings, webhook_deliveries, webhooks, outbox, audit_log, resources, record_relations, records, schema_versions, collections, api_keys, sessions, users CASCADE;
