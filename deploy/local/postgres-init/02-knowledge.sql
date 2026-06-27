-- Historical & Knowledge store (design §8.6): player/team stats and records the
-- planner/generator queries to enrich commentary ("his first ton vs this side
-- since 2023"). Structured retrieval by subject + situational tags works today;
-- the embedding column is ready for semantic ranking once an embedder is wired.

CREATE TABLE IF NOT EXISTS knowledge (
    id           SERIAL PRIMARY KEY,
    domain       TEXT NOT NULL,                 -- cricket | football
    subject_id   TEXT NOT NULL,                 -- p_kohli, team_rcb, ...
    subject_name TEXT,
    fact         TEXT NOT NULL,                 -- the enrichment sentence
    tags         TEXT[] NOT NULL DEFAULT '{}',  -- situational: boundary, chase, death_overs, vs_bumrah
    numbers      INT[]  NOT NULL DEFAULT '{}',  -- grounded numbers in `fact` (so the filter allows them)
    embedding    vector(384),                   -- optional semantic vector (future)
    weight       REAL   NOT NULL DEFAULT 1.0
);

CREATE INDEX IF NOT EXISTS knowledge_subject_idx ON knowledge (domain, subject_id);
CREATE INDEX IF NOT EXISTS knowledge_tags_idx ON knowledge USING GIN (tags);

-- Seed a few grounded facts for the demo subjects (idempotent).
INSERT INTO knowledge (domain, subject_id, subject_name, fact, tags, numbers, weight)
SELECT * FROM (VALUES
    ('cricket','p_kohli','V Kohli','Kohli averages 52 in run-chases, the best among active batters.', ARRAY['chase','batter'], ARRAY[52], 1.5),
    ('cricket','p_kohli','V Kohli','This is Kohli''s 8th boundary of the innings.', ARRAY['boundary','batter'], ARRAY[8], 1.0),
    ('cricket','p_bumrah','J Bumrah','Bumrah has conceded just 6 runs an over at the death this season.', ARRAY['death_overs','bowler'], ARRAY[6], 1.2),
    ('cricket','p_bumrah','J Bumrah','Bumrah has dismissed Kohli 3 times in this fixture.', ARRAY['wicket','bowler','vs_kohli'], ARRAY[3], 1.4),
    ('football','p_saka','B Saka','Saka has scored in 4 consecutive Champions League games.', ARRAY['goal','scorer'], ARRAY[4], 1.5),
    ('football','team_arsenal','Arsenal','Arsenal have not lost at home in 19 European matches.', ARRAY['goal','team'], ARRAY[19], 1.0)
) AS v(domain, subject_id, subject_name, fact, tags, numbers, weight)
WHERE NOT EXISTS (SELECT 1 FROM knowledge LIMIT 1);
