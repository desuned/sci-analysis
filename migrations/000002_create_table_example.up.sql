SET search_path = public;

CREATE TABLE IF NOT EXISTS example (
    uuid       uuid PRIMARY KEY,
    example    text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS example_created_at_idx ON example (created_at DESC);
