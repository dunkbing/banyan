package app

import (
	"context"

	"banyan/server/internal/live"
)

// The live hub.
func init() {
	register(func(m *Mount) error {
		hub := live.Of(m.DB)
		// After the drain the live sockets close with 1012, so the clients reconnect at once.
		m.OnShutdown("live sockets", func(context.Context) error {
			hub.Shutdown()
			return nil
		})
		return nil
	})
}
