package app

import (
	"banyan/server/internal/backupitems"
	"banyan/server/internal/identity"
)

func init() {
	register(func(m *Mount) error {
		backupitems.Register(m.Router, m.Auth, identity.NewStore(m.DB), m.Backups,
			backupitems.NewStore(m.DB, m.Uploads))
		return nil
	})
}
