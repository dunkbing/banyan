package app

import (
	"banyan/server/internal/hooks"
	"banyan/server/internal/platform/config"
	"banyan/server/internal/webhooks"
)

// Outgoing webhooks (D8b): the routes, the capture of task events in audit.Record, and the webhook.deliver job.
func init() {
	register(func(m *Mount) error {
		development := m.Config.Environment == config.EnvironmentDevelopment
		appKey := (*[32]byte)(m.Config.AppKey)
		webhooks.Register(m.Router, webhooks.NewHandlers(m.DB, m.Auth, appKey, development))
		hooks.CaptureTaskEvent = webhooks.Capture()
		return m.Job(webhooks.JobKind(), webhooks.NewDeliverer(m.DB, appKey, development).Deliver)
	})
}
