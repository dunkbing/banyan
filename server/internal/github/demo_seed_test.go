package github_test

import (
	"context"
	"testing"

	"banyan/server/internal/github"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/timestamp"
	"banyan/server/internal/tasks"
	"banyan/server/internal/testdb"
)

// The demo seed: `banyan seed` may run again on the same
// database, and the developer gets the sample GitHub notices.
func TestTheDemoSeedRunsTwiceAndAddsNotices(t *testing.T) {
	testdb.EachBackend(t, func(t *testing.T, database *db.Database) {
		ctx := context.Background()
		owner := testdb.User(t, database, "owner@example.com")
		member := testdb.User(t, database, "mia@example.com")
		workspace := testdb.Workspace(t, database, owner, "Banyan")
		testdb.Member(t, database, workspace, member, "member")
		project, err := tasks.NewStore(database).CreateProject(ctx, workspace, owner, "General", "GEN", "#7c3aed", false,
			"setup", timestamp.Now())
		if err != nil {
			t.Fatal(err)
		}
		var key [32]byte
		for range 2 {
			if seeded, err := github.SeedDemo(ctx, database, key, workspace, project.ID, owner, member); err != nil || !seeded {
				t.Fatalf("seed: %v %v", seeded, err)
			}
		}
		var notices int64
		if err := database.Pool().QueryRowContext(ctx, "SELECT COUNT(*) FROM notifications WHERE kind LIKE 'github_%' "+
			"AND recipient_user_id = $1", owner.String()).Scan(&notices); err != nil {
			t.Fatal(err)
		}
		if notices < 2 {
			t.Fatalf("%d notices", notices)
		}
	})
}
