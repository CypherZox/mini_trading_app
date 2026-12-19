CREATE TABLE watchlist_items (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    symbol     text        NOT NULL CHECK (symbol <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, symbol)
);

-- The home list reads a user's watchlist newest first.
CREATE INDEX watchlist_items_user_created_idx ON watchlist_items (user_id, created_at DESC);
