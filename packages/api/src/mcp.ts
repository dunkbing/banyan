/** The scoped MCP endpoint of the Banyan server at `origin` (docs/mcp.md). */
export function mcpUrl(origin: string): string {
  return `${origin.replace(/\/+$/, '')}/mcp`
}

/** The terminal commands that add the Banyan MCP server to each supported client, in the order docs/mcp.md shows them. */
export function mcpClientCommands(url: string): { client: string; command: string; signIn: string }[] {
  return [
    { client: 'Claude', command: `claude mcp add --scope user --transport http banyan ${url}`, signIn: 'Start Claude, enter /mcp, select banyan and authenticate.' },
    { client: 'Codex', command: `codex mcp add banyan --url ${url}\ncodex mcp login banyan`, signIn: 'The login command opens Banyan in your browser.' },
    { client: 'Grok', command: `grok mcp add --scope user --transport http banyan ${url}`, signIn: 'Start Grok, enter /mcps and authenticate.' },
  ]
}

/** An MCP client the signed-in person approved (`GET /api/v1/oauth/grants`). */
export type OAuthConnection = { id: string; client_name: string; workspace_name: string; project_names: string[]; all_projects: boolean; scope: string; created_at: number }
