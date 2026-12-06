package restoredrill

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"

	"k8s.io/apimachinery/pkg/util/validation"
)

// Target is an operator-approved database and its expected contents. The
// platform database uses an empty App. Nothing is discovered or opted in
// automatically.
type Target struct {
	App               string `json:"app"`
	Namespace         string `json:"namespace"`
	Claim             string `json:"claim"`
	Destination       string `json:"destination"`
	Database          string `json:"database"`
	User              string `json:"user"`
	Schema            string `json:"schema"`
	Table             string `json:"table"`
	MigrationTable    string `json:"migrationTable,omitempty"`
	MigrationColumn   string `json:"migrationColumn,omitempty"`
	ExpectedMigration string `json:"expectedMigration,omitempty"`
	MinRows           int    `json:"minRows"`
	Major             int    `json:"major"`
	MaxGiB            int    `json:"maxGiB,omitempty"`
	Monthly           bool   `json:"monthly"`
}

var identifier = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
var migration = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,128}$`)

func ParseTargets(raw string) ([]Target, error) {
	if raw == "" {
		return nil, nil
	}
	var targets []Target
	if err := json.Unmarshal([]byte(raw), &targets); err != nil {
		return nil, fmt.Errorf("RESTORE_DRILL_TARGETS is not a valid JSON array")
	}
	seen := map[string]bool{}
	for i, t := range targets {
		if seen[t.App] || t.MinRows < 1 || t.Major < 14 || t.Major > 18 || t.MaxGiB < 0 || t.MaxGiB > 128 {
			return nil, fmt.Errorf("invalid or duplicate restore target at position %d", i+1)
		}
		for _, name := range []string{t.Namespace, t.Claim, t.Destination} {
			if len(validation.IsDNS1123Label(name)) > 0 {
				return nil, fmt.Errorf("invalid Kubernetes name in restore target at position %d", i+1)
			}
		}
		for _, name := range []string{t.Database, t.User, t.Schema, t.Table} {
			if !identifier.MatchString(name) {
				return nil, fmt.Errorf("invalid PostgreSQL identifier in restore target at position %d", i+1)
			}
		}
		if (t.MigrationTable != "" || t.MigrationColumn != "" || t.ExpectedMigration != "") &&
			(!identifier.MatchString(t.MigrationTable) || !identifier.MatchString(t.MigrationColumn) || !migration.MatchString(t.ExpectedMigration)) {
			return nil, fmt.Errorf("invalid migration table in restore target at position %d", i+1)
		}
		if t.MaxGiB == 0 {
			targets[i].MaxGiB = 10
		}
		seen[t.App] = true
	}
	return targets, nil
}

func (t Target) Image() string { return "postgres:" + strconv.Itoa(t.Major) + "-alpine" }
