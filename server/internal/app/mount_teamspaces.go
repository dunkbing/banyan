package app

import "banyan/server/internal/teamspaces"

func init() {
	register(func(m *Mount) error {
		teamspaces.Register(m.Router, m.Auth, teamspaces.NewStore(m.DB))
		return nil
	})
}
