ALTER TABLE channel_members
    ADD COLUMN IF NOT EXISTS last_read_at timestamptz,
    ADD COLUMN IF NOT EXISTS last_read_message_id uuid;
