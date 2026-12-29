package app

import "banyan/server/internal/attachments"

func init() {
	register(func(m *Mount) error {
		attachments.Register(m.Router, m.Auth, attachments.NewStore(m.DB, m.Uploads))
		return nil
	})
}
