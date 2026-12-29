package billing

import (
	"context"
	"database/sql"
	"net/http"

	"banyan/server/internal/hooks"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
)

// SetHooks sets the hooks that lower packages call into billing. Call it only when billing is configured: the
// defaults are the self-hosted behavior (no limits, never read-only, nothing queued).
func (b *Billing) SetHooks() {
	trial := b.config.Trial
	hooks.EnsureTrialCapacity = func(ctx context.Context, tx *sql.Tx, workspaceID id.ID, limit hooks.TrialLimit, added int64) error {
		return ensureTrialCapacity(ctx, tx, trial, workspaceID, limit, added)
	}
	hooks.CollabReadOnly = func(r *http.Request) bool { return CollabReadOnly(r) }
	hooks.WorkspaceReadOnly = func(ctx context.Context, workspaceID id.ID) (bool, error) {
		access, err := workspaceAccess(ctx, b.db, workspaceID, trial)
		return access == ReadOnly, err
	}
	hooks.WriteAccess = func(ctx context.Context, workspaceID id.ID) (hooks.WorkspaceAccess, error) {
		access, err := workspaceAccess(ctx, b.db, workspaceID, trial)
		return hooks.WorkspaceAccess(access), err
	}
	hooks.CountTrials = func(ctx context.Context) (*hooks.TrialCounts, error) { return trialCounts(ctx, b.db, trial) }
	hooks.RememberTrial = rememberTrial
	hooks.EnqueueCustomerEmails = enqueueCustomerEmails
	hooks.CancelSubscriptionOnDelete = func(ctx context.Context, tx *sql.Tx, workspaceID id.ID, now timestamp.Millis) error {
		return cancelOnDelete(ctx, tx, workspaceID, now)
	}
}
