-- Quick-connect terminal sessions (A15).
--
-- A quick session belongs to no saved host: host_id stays NULL and the target
-- (address/port/username) is only a snapshot. The quick flag distinguishes
-- these sessions reliably from saved-host sessions whose host was later
-- deleted (deleting a host also sets host_id to NULL via ON DELETE SET NULL).
-- As with every terminal_sessions row, no credentials, private keys,
-- passphrases, proxy passwords or tokens are stored.
ALTER TABLE terminal_sessions ADD COLUMN quick INTEGER NOT NULL DEFAULT 0;
