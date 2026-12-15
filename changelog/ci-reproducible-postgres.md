audience: developers
level: silent
---
CI no longer runs `db/test-setup.sh`: the `ci` image starts Postgres itself, and the db, library, service and meta-generate tasks run the same yarn commands developers run locally against any Postgres 15 with `TEST_DB_URL` set. The db-upgrade check is now `yarn workspace @taskcluster/db test:upgrade`.
