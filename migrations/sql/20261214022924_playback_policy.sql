-- +goose Up
-- Append-only revisions are also the audit trail. NULL denotes global scope.
CREATE TABLE playback_policy_revisions (
    revision bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id integer REFERENCES users(id) ON DELETE CASCADE,
    device_id text NOT NULL DEFAULT '',
    rule jsonb NOT NULL,
    actor_id integer NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    CHECK (device_id = '' OR account_id IS NOT NULL)
);
CREATE INDEX playback_policy_scope ON playback_policy_revisions(account_id, device_id, revision DESC);
ALTER TABLE playback_v3_attempts ADD COLUMN policy_decision jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE playback_v3_attempts DROP COLUMN policy_decision;
DROP TABLE playback_policy_revisions;
