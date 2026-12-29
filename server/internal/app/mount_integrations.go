package app

import (
	"context"
	"log/slog"

	"banyan/server/internal/apitokens"
	"banyan/server/internal/github"
	"banyan/server/internal/integrations"
	"banyan/server/internal/platform/config"
	"banyan/server/internal/platform/timestamp"
	"banyan/server/internal/tasks"
)

// GitHub and Discord integrations (D10): their routes and the GitHub app, with the start-up reconcile of GitHub
// task attribution.
func init() {
	register(func(m *Mount) error {
		store := tasks.NewStore(m.DB)
		m.Startup("reconcile_github_attribution", func(ctx context.Context) error {
			return store.ReconcileGithubAttribution(ctx, timestamp.Now())
		})
		development := m.Config.Environment == config.EnvironmentDevelopment
		// Development only: sample pull requests from a local stand-in for GitHub (BANYAN_DEV_DEMO_GITHUB=1).
		endpoints := github.Production()
		if development && github.DemoEnabled() {
			base, err := github.StartDemoGithub()
			if err != nil {
				return err
			}
			slog.Info("demo GitHub with sample pull requests", "base", base.String())
			endpoints = github.Local(base)
		}
		var key *[32]byte
		if m.Config.AppKey != nil {
			value := [32]byte(*m.Config.AppKey)
			key = &value
		}
		integrations.Register(m.Router, integrations.Options{
			Auth:               m.Auth,
			Tasks:              store,
			Tokens:             apitokens.NewStore(m.DB),
			Github:             github.NewService(m.DB, key, github.NewClient(endpoints), m.Config.HTTP.PublicOrigin),
			AllowRequestOrigin: development,
			NativeRedirects:    m.Config.HTTP.DevNativeRedirects,
		})
		return nil
	})
}
