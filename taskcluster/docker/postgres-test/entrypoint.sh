#!/bin/bash
# Start the bundled Postgres server (reachable at $TEST_DB_URL) before running
# the task command, so tasks need no Postgres setup of their own.  The tests
# create the per-service users they need.
if [ "$(id -u)" = 0 ] && ! pg_ctlcluster 15 main status >/dev/null 2>&1; then
    pg_ctlcluster 15 main start || echo "WARNING: could not start Postgres; tests using TEST_DB_URL will fail" >&2
fi
exec "$@"
