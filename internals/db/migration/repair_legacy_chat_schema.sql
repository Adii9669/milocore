BEGIN;

SET LOCAL lock_timeout = '5s';

DO $$
DECLARE
    target_schema text := current_schema();
    target_table text;
    has_crew_id boolean;
    has_channel_id boolean;
BEGIN
    IF (to_regclass(format('%I.crews', target_schema)) IS NULL) =
       (to_regclass(format('%I.channels', target_schema)) IS NULL) THEN
        RAISE EXCEPTION 'Expected exactly one of crews and channels in schema %', target_schema;
    END IF;
    IF (to_regclass(format('%I.crew_members', target_schema)) IS NULL) =
       (to_regclass(format('%I.channel_members', target_schema)) IS NULL) THEN
        RAISE EXCEPTION 'Expected exactly one of crew_members and channel_members in schema %', target_schema;
    END IF;

    IF to_regclass(format('%I.crews', target_schema)) IS NOT NULL THEN
        ALTER TABLE crews RENAME TO channels;
    END IF;
    IF to_regclass(format('%I.crew_members', target_schema)) IS NOT NULL THEN
        ALTER TABLE crew_members RENAME TO channel_members;
    END IF;

    FOREACH target_table IN ARRAY ARRAY['channel_members', 'messages', 'plans'] LOOP
        IF target_table = 'plans' AND to_regclass(format('%I.plans', target_schema)) IS NULL THEN
            CONTINUE;
        END IF;
        SELECT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = target_schema AND table_name = target_table AND column_name = 'crew_id'
        ), EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = target_schema AND table_name = target_table AND column_name = 'channel_id'
        )
        INTO has_crew_id, has_channel_id;

        IF has_crew_id = has_channel_id THEN
            RAISE EXCEPTION 'Expected exactly one of crew_id and channel_id in %.%', target_schema, target_table;
        END IF;
        IF has_crew_id THEN
            EXECUTE format('ALTER TABLE %I.%I RENAME COLUMN crew_id TO channel_id', target_schema, target_table);
        END IF;
    END LOOP;
END $$;

ALTER TABLE channel_members
    ADD COLUMN IF NOT EXISTS last_read_at timestamptz,
    ADD COLUMN IF NOT EXISTS last_read_message_id uuid;

CREATE TABLE IF NOT EXISTS message_user_deletions (
    message_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamptz,
    PRIMARY KEY (message_id, user_id)
);

SELECT id, name, owner_id FROM channels LIMIT 0;
SELECT channel_id, user_id, role, joined_at, last_read_at, last_read_message_id FROM channel_members LIMIT 0;
SELECT id, channel_id, sender_id, receiver_id, read, delivered, created_at, content, file_name FROM messages LIMIT 0;
SELECT message_id, user_id FROM message_user_deletions LIMIT 0;

COMMIT;
