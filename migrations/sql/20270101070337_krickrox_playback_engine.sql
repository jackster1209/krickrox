-- +goose Up
-- Publish one bounded policy graph per generation. The independent switch
-- remains writable without decoding a damaged document.
CREATE TABLE playback_engine (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 generation bigint NOT NULL DEFAULT 0 CHECK (generation >= 0),
 enabled boolean NOT NULL DEFAULT false,
 document jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(document)='object')
);
INSERT INTO playback_engine DEFAULT VALUES;
CREATE TABLE playback_engine_edits (
 generation bigint PRIMARY KEY,
 actor_id integer NOT NULL,
 action text NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX playback_engine_latest_device ON playback_v3_attempts
 (user_id,(policy_decision#>>'{policy,engine,trace,facts,device}'),created_at DESC)
 WHERE policy_decision#>>'{policy,engine,trace,facts,device}' IS NOT NULL;

-- +goose Down
DROP INDEX playback_engine_latest_device;
DROP TABLE playback_engine_edits;
DROP TABLE playback_engine;
