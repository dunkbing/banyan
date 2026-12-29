package app

import (
	"banyan/server/internal/agents"
	"banyan/server/internal/chat"
	"banyan/server/internal/mailer"
	"banyan/server/internal/platform/config"
)

// Chat and its agents: conversations, messages, read state, the live socket, files, emoji, stickers, safety and integrations
// (D6).
func init() {
	register(func(m *Mount) error {
		cfg := m.Config
		services := chat.Services{
			PublicOrigin: cfg.HTTP.PublicOrigin,
			Development:  cfg.Environment == config.EnvironmentDevelopment,
			Mailer:       mailer.New(m.DB, cfg.AppKey, cfg.HTTP.PublicOrigin, cfg.Instance.SMTP),
		}
		if cfg.AppKey != nil {
			services.AppKey = (*[32]byte)(cfg.AppKey)
		}
		poster := chat.Register(m.Router, m.Auth, chat.NewStore(m.DB).WithUploads(m.Uploads), services)
		var model *agents.Model
		if cfg.Model.URL != "" {
			model = &agents.Model{URL: cfg.Model.URL, Name: cfg.Model.Name, Key: cfg.Model.Key.Expose()}
		}
		gateway := agents.New(m.DB, poster, model, cfg.HTTP.PublicOrigin)
		agents.Register(m.Router, m.Auth, gateway)
		poster.OnMessage(gateway.Handle)
		m.Startup("agents", gateway.Start)
		return nil
	})
}
