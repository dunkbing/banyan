package collab

import (
	"banyan/server/internal/live"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
)

// Revalidate makes every connection of the workspace (all workspaces with nil) re-check its access now;
// connections that lost it are closed (4401/4403/4404).
func (h *Hub) Revalidate(workspaceID *id.ID) {
	h.revalidateHere(workspaceID)
}

func (h *Hub) revalidateHere(workspaceID *id.ID) {
	for _, r := range h.loadedRooms() {
		ws, ok := r.workspace()
		if workspaceID == nil || (ok && ws == *workspaceID) {
			r.send(outbound{kind: outRevalidate})
		}
	}
}

// RevalidateDatabase is Revalidate on the database's hub, the implementation of hooks.RevalidateDocs. The /live
// and /events sockets check their access too.
func RevalidateDatabase(database *db.Database, workspaceID *id.ID) {
	if l := live.Existing(database); l != nil {
		l.RevalidateHere(workspaceID)
	}
	if h := Existing(database); h != nil {
		h.Revalidate(workspaceID)
	}
}
