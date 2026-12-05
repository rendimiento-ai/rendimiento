package store

import (
	"context"
	"testing"
	"time"
)

func TestRestoreDrillStatuses(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "restore-drill", Repo: "example/restore-drill", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	save := func(id, backup, result string, appID *int64, ago time.Duration) {
		t.Helper()
		finished := now.Add(-ago)
		err := s.SaveRestoreDrill(ctx, RestoreDrill{
			ID: id, AppID: appID, Backup: backup, StartedAt: finished.Add(-time.Minute),
			FinishedAt: finished, Result: result,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	save("platform-failed", "backup-platform", "restore_failed", nil, 0)
	save("app-good", "backup-first", "verified", &app.ID, time.Hour)
	save("app-failed", "backup-second", "data_mismatch", &app.ID, 0)
	save("app-failed", "backup-second", "verified", &app.ID, 0)
	save("app-older", "backup-earlier", "verified", &app.ID, 2*time.Hour)
	got, err := s.RestoreDrillStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].App != "" || got[0].LastSuccess != nil ||
		got[0].LastAttempt.ID != "platform-failed" {
		t.Fatalf("platform outcome: %+v", got)
	}
	row := got[1]
	if row.App != app.Name || row.LastAttempt.Result != "data_mismatch" ||
		row.LastSuccess == nil || row.LastSuccess.Backup != "backup-first" ||
		!row.LastSuccess.FinishedAt.Equal(now.Add(-time.Hour)) {
		t.Fatalf("application outcome: %+v", row)
	}
}
