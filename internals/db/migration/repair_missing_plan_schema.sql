BEGIN;

SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title varchar(200) NOT NULL CONSTRAINT chk_plans_title_nonblank CHECK (length(btrim(title)) > 0),
    description text,
    creator_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel_id uuid REFERENCES channels(id) ON DELETE CASCADE,
    dm_user_low_id uuid REFERENCES users(id) ON DELETE CASCADE,
    dm_user_high_id uuid REFERENCES users(id) ON DELETE CASCADE,
    start_at timestamptz NOT NULL,
    end_at timestamptz,
    location varchar(255),
    status varchar(24) NOT NULL DEFAULT 'open'
        CONSTRAINT chk_plans_status CHECK (status IN ('open', 'confirmed', 'completed', 'cancelled')),
    created_at timestamptz,
    updated_at timestamptz,
    CONSTRAINT chk_plans_chat_target CHECK (
        (channel_id IS NOT NULL AND dm_user_low_id IS NULL AND dm_user_high_id IS NULL)
        OR (channel_id IS NULL AND dm_user_low_id IS NOT NULL AND dm_user_high_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_plans_creator_id ON plans (creator_id);
CREATE INDEX IF NOT EXISTS idx_plans_channel_id ON plans (channel_id);
CREATE INDEX IF NOT EXISTS idx_plans_dm_user_low_id ON plans (dm_user_low_id);
CREATE INDEX IF NOT EXISTS idx_plans_dm_user_high_id ON plans (dm_user_high_id);
CREATE INDEX IF NOT EXISTS idx_plans_start_at ON plans (start_at);
CREATE INDEX IF NOT EXISTS idx_plans_status ON plans (status);

CREATE TABLE IF NOT EXISTS plan_participants (
    plan_id uuid NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status varchar(24) NOT NULL
        CONSTRAINT chk_plan_participant_status CHECK (status IN ('in', 'maybe', 'cant_make_it')),
    created_at timestamptz,
    updated_at timestamptz,
    PRIMARY KEY (plan_id, user_id)
);

CREATE TABLE IF NOT EXISTS plan_polls (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id uuid NOT NULL UNIQUE REFERENCES plans(id) ON DELETE CASCADE,
    question varchar(240) NOT NULL CONSTRAINT chk_plan_polls_question CHECK (length(btrim(question)) > 0),
    created_at timestamptz,
    updated_at timestamptz
);

CREATE TABLE IF NOT EXISTS plan_poll_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    poll_id uuid NOT NULL REFERENCES plan_polls(id) ON DELETE CASCADE,
    text varchar(200) NOT NULL CONSTRAINT chk_plan_poll_options_text CHECK (length(btrim(text)) > 0),
    created_at timestamptz
);

CREATE INDEX IF NOT EXISTS idx_plan_poll_options_poll_id ON plan_poll_options (poll_id);

CREATE TABLE IF NOT EXISTS plan_poll_votes (
    option_id uuid NOT NULL REFERENCES plan_poll_options(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz,
    PRIMARY KEY (option_id, user_id)
);

SELECT id, creator_id, channel_id, dm_user_low_id, dm_user_high_id, start_at, status, updated_at FROM plans LIMIT 0;
SELECT plan_id, user_id, status FROM plan_participants LIMIT 0;
SELECT id, plan_id, question FROM plan_polls LIMIT 0;
SELECT id, poll_id, text FROM plan_poll_options LIMIT 0;
SELECT option_id, user_id FROM plan_poll_votes LIMIT 0;

COMMIT;
