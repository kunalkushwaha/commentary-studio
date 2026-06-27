-- Enable pgvector for semantic retrieval in the Historical & Knowledge store.
-- Runs automatically on first container start (empty data volume).
CREATE EXTENSION IF NOT EXISTS vector;
