#!/bin/sh
# Exercise a PostgreSQL logical restore with fixtures only.
set -eu

if [ "$(id -u)" -eq 0 ]; then
    exec gosu postgres sh < "$0"
fi

umask 077
sandbox=$(mktemp -d /tmp/rendimiento-restore.XXXXXXXX)
cleanup() {
    if [ -f "$sandbox/data/postmaster.pid" ]; then
        pg_ctl -D "$sandbox/data" -m immediate -w stop >/dev/null || return 1
    fi
    rm -rf -- "$sandbox"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

# Do not inherit connection settings. This server listens on a private Unix
# socket only and the cluster is owned by this invocation.
unset PGHOST PGHOSTADDR PGPORT PGDATABASE PGUSER PGSERVICE PGSERVICEFILE PGOPTIONS
export PGHOST="$sandbox" PGPORT=5432 PGUSER="$(id -un)" PGDATABASE=postgres
initdb -D "$sandbox/data" --auth=trust --no-instructions >/dev/null
pg_ctl -D "$sandbox/data" -o "-c listen_addresses='' -k $sandbox" \
    -l "$sandbox/postgres.log" -t 30 -w start >/dev/null

createdb source_fixture
createdb restored_fixture
createdb damaged_fixture
psql -X -v ON_ERROR_STOP=1 -d source_fixture <<'SQL'
CREATE TABLE restore_probe (id integer PRIMARY KEY, marker text NOT NULL);
INSERT INTO restore_probe VALUES (1, 'rendimiento-restore-fixture');
SQL

pg_dump --format=custom --file="$sandbox/valid.dump" source_fixture
pg_restore --single-transaction --exit-on-error --dbname=restored_fixture \
    "$sandbox/valid.dump"
result=$(psql -XAt -v ON_ERROR_STOP=1 -d restored_fixture \
    -c "SELECT count(*) = 1 AND bool_and(id = 1 AND marker = 'rendimiento-restore-fixture') FROM restore_probe")
test "$result" = t

head -c 8 "$sandbox/valid.dump" > "$sandbox/damaged.dump"
if pg_restore --single-transaction --exit-on-error --dbname=damaged_fixture \
    "$sandbox/damaged.dump" >"$sandbox/damaged.log" 2>&1; then
    echo 'Damaged backup unexpectedly restored' >&2
    exit 1
fi
result=$(psql -XAt -v ON_ERROR_STOP=1 -d damaged_fixture \
    -c "SELECT to_regclass('public.restore_probe') IS NULL")
test "$result" = t
echo 'Valid backup restored and verified; truncated backup rejected'
