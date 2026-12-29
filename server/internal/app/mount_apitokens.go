package app

import "banyan/server/internal/apitokens"

func init() {
	register(func(m *Mount) error {
		apitokens.Register(m.Router, m.Auth, apitokens.NewStore(m.DB))
		return nil
	})
}
