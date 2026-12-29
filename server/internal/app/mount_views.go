package app

import "banyan/server/internal/views"

func init() {
	register(func(m *Mount) error {
		views.Register(m.Router, m.Auth, views.NewStore(m.DB))
		return nil
	})
}
