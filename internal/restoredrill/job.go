package restoredrill

import (
	"strconv"

	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

// The copy deliberately has no Service, mounted credentials or cluster
// identity. Startup configuration is made in the pod; verification returns
// only a Boolean and never prints database rows.
const verifyScript = `
set -eu
export PGDATA=/restore/pgdata
test -d "$PGDATA" && test ! -L "$PGDATA"
test "$(cat "$PGDATA/PG_VERSION")" = "$PG_MAJOR"
# This mount is a newly provisioned restore copy. A live snapshot can
# retain its server's PID file and permissions that PostgreSQL won't accept.
chmod 0700 "$PGDATA"
rm -f -- "$PGDATA/postmaster.pid"
umask 077
socket=$(mktemp -d /tmp/restore.XXXXXX)
printf 'local all all trust\n' > "$socket/pg_hba.conf"
touch "$socket/postgresql.conf"
trap 'pg_ctl -D "$PGDATA" -m immediate -w stop >/dev/null 2>&1 || true' EXIT
pg_ctl -D "$PGDATA" -w -t 90 -l "$socket/postgres.log" \
  -o "-c config_file=$socket/postgresql.conf -c hba_file=$socket/pg_hba.conf -c listen_addresses='' -k $socket -c unix_socket_permissions=0700 -c shared_preload_libraries='' -c session_preload_libraries='' -c local_preload_libraries='' -c archive_mode=off -c restore_command='' -c primary_conninfo=''" start
export PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=30000"
query() { psql -XAtw -v ON_ERROR_STOP=1 -h "$socket" -U "$PGUSER" -d "$PGDATABASE" -c "$1"; }
exists=$(query "SELECT to_regclass('\"$CHECK_SCHEMA\".\"$CHECK_TABLE\"') IS NOT NULL")
test "$exists" = t || exit 42
result=$(query "SELECT count(*) >= $MIN_ROWS FROM \"$CHECK_SCHEMA\".\"$CHECK_TABLE\"")
test "$result" = t || exit 42
if [ -n "$MIGRATION_TABLE" ]; then
  exists=$(query "SELECT to_regclass('\"$CHECK_SCHEMA\".\"$MIGRATION_TABLE\"') IS NOT NULL")
  test "$exists" = t || exit 42
  result=$(query "SELECT EXISTS (SELECT 1 FROM \"$CHECK_SCHEMA\".\"$MIGRATION_TABLE\" WHERE \"$MIGRATION_COLUMN\"::text IN ('$EXPECTED_MIGRATION', 'migrations/$EXPECTED_MIGRATION'))")
  test "$result" = t || exit 42
fi
echo 'Restored PostgreSQL data verified'
`

func verifyJob(namespace, owner string, t Target) *batch.Job {
	labels := map[string]string{ownerLabel: owner}
	return &batch.Job{
		ObjectMeta: meta.ObjectMeta{Name: "verify", Namespace: namespace, Labels: labels},
		Spec: batch.JobSpec{
			BackoffLimit: ptr.To(int32(0)), ActiveDeadlineSeconds: ptr.To(int64(420)),
			Template: core.PodTemplateSpec{ObjectMeta: meta.ObjectMeta{Labels: labels}, Spec: core.PodSpec{
				RestartPolicy: core.RestartPolicyNever, AutomountServiceAccountToken: ptr.To(false),
				SecurityContext: &core.PodSecurityContext{RunAsNonRoot: ptr.To(true), RunAsUser: ptr.To(int64(70)), RunAsGroup: ptr.To(int64(70)), SeccompProfile: &core.SeccompProfile{Type: core.SeccompProfileTypeRuntimeDefault}},
				Volumes: []core.Volume{
					{Name: "copy", VolumeSource: core.VolumeSource{PersistentVolumeClaim: &core.PersistentVolumeClaimVolumeSource{ClaimName: "copy"}}},
					{Name: "tmp", VolumeSource: core.VolumeSource{EmptyDir: &core.EmptyDirVolumeSource{}}},
				},
				Containers: []core.Container{{
					Name: "verify", Image: t.Image(), Command: []string{"sh", "-ec", verifyScript},
					SecurityContext: &core.SecurityContext{AllowPrivilegeEscalation: ptr.To(false), ReadOnlyRootFilesystem: ptr.To(true), Capabilities: &core.Capabilities{Drop: []core.Capability{"ALL"}}},
					VolumeMounts:    []core.VolumeMount{{Name: "copy", MountPath: "/restore"}, {Name: "tmp", MountPath: "/tmp"}},
					Env: []core.EnvVar{
						{Name: "PG_MAJOR", Value: strconv.Itoa(t.Major)}, {Name: "PGUSER", Value: t.User}, {Name: "PGDATABASE", Value: t.Database},
						{Name: "CHECK_SCHEMA", Value: t.Schema}, {Name: "CHECK_TABLE", Value: t.Table}, {Name: "MIN_ROWS", Value: strconv.Itoa(t.MinRows)},
						{Name: "MIGRATION_TABLE", Value: t.MigrationTable}, {Name: "MIGRATION_COLUMN", Value: t.MigrationColumn},
						{Name: "EXPECTED_MIGRATION", Value: t.ExpectedMigration},
					},
					Resources: core.ResourceRequirements{Requests: core.ResourceList{core.ResourceCPU: resource.MustParse("100m"), core.ResourceMemory: resource.MustParse("128Mi")}, Limits: core.ResourceList{core.ResourceCPU: resource.MustParse("1"), core.ResourceMemory: resource.MustParse("512Mi")}},
				}},
			}},
		},
	}
}
