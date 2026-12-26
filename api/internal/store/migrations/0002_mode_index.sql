-- The summary reads one mode's fills in the order they happened, so index exactly that. Nothing
-- queries by filled_at alone.
CREATE INDEX trades_mode_filled_at_idx ON trades (mode, filled_at, id);
DROP INDEX trades_filled_at_idx;
