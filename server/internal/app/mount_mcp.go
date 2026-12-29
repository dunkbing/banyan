package app

import (
	"banyan/server/internal/apitokens"
	"banyan/server/internal/mcp"
	"banyan/server/internal/oauth"
	"banyan/server/internal/tokenapi"
)

func init() {
	register(func(m *Mount) error {
		version := ""
		if m.Backups != nil {
			version = m.Backups.AppVersion()
		}
		server := mcp.NewServer(apitokens.NewStore(m.DB), oauth.New(m.DB, m.Config.HTTP.PublicOrigin),
			mcp.NewTools(mcp.NewCalls(withPublicMail(m, tokenapi.New(m.DB, m.Config.HTTP.PublicOrigin).WithUploads(m.Uploads).WithSearch(SearchService(m))))),
			m.Config.HTTP.PublicOrigin, version)
		mcp.Register(m.Router, server)
		return nil
	})
}
