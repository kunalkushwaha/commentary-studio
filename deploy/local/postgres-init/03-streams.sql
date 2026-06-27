-- Stream registry (multi-tenant control plane, design §10 / P3-1). Each
-- registered stream carries its domain + persona + language + an API key for
-- the owning tenant. The spine resolves per-stream config from here, so one
-- engine serves many independently-configured streams.

CREATE TABLE IF NOT EXISTS streams (
    stream_id  TEXT PRIMARY KEY,
    tenant     TEXT NOT NULL DEFAULT 'default',
    domain     TEXT NOT NULL,
    persona_id TEXT NOT NULL DEFAULT 'neutral-en-anchor',
    language   TEXT NOT NULL DEFAULT 'en',
    api_key    TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS streams_api_key_idx ON streams (api_key);

-- Demo registrations (idempotent): the cricket demo speaks excited Hindi, the
-- football demo an excited English hype voice.
INSERT INTO streams (stream_id, tenant, domain, persona_id, language, api_key)
SELECT * FROM (VALUES
    ('demo-rcb-mi',    'demo', 'cricket',  'excited-hi-anchor', 'hi', 'demo-key-1'),
    ('ipl-final-demo', 'demo', 'cricket',  'massy-english',     'en', 'demo-key-1'),
    ('ucl-final',      'demo', 'football', 'excited-en-hype',   'en', 'demo-key-2')
) AS v(stream_id, tenant, domain, persona_id, language, api_key)
ON CONFLICT (stream_id) DO NOTHING;
