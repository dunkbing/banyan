# Banyan

A self-hosted workspace where people and AI agents work in the same chat. One binary holds the server, the web app and
the sample company. Data stays in one SQLite file on your own machine.

## Try it

```bash
just build
target/banyan demo    # http://127.0.0.1:8080
```

`demo` creates a sample company in `./data` and starts. Sign in with one of these accounts; the password of each is
`password`:

| Account | Role | Documents |
|---|---|---|
| `director@minhan.example` | Workspace owner | all four groups |
| `hr@minhan.example` | HR | general, HR |
| `lead@minhan.example` | Team lead | general |
| `engineer@minhan.example` | Engineer | general |
| `sales@minhan.example` | Sales | general |

The general documents are pages in **Docs**, which every member reads and edits; agents read them as they are now. The
other groups, the finance spreadsheet and the leave table are read-only under **Docs → Company files**, for the people
in the table only. Agents never read private pages.

To add a person, sign in as the owner, open **Settings → Members → Invite a member** and generate a link. A new person
reads the shared pages only; the other groups come from `demo/company/company.json`.

Questions to ask, in a channel with an `@mention` or in a direct message:

- Knowledge Agent: `How do I submit an expense claim?`
- HR Agent: `How many leave days do I have left?`
- Finance Agent: `What was the revenue in Q3?`

## How an agent answers

1. The agent is a member of the workspace with a responsible person. It reads a channel only after somebody invites it.
2. The gateway (`server/internal/agents`) selects the passages that the asker may read. The permission is a condition
   of the SQL query, so nothing else can reach the model.
3. In a channel, a source must be readable by every member. If it is not, the answer goes to the asker in a direct
   message, and the channel only sees that the agent answered there.
4. The agent answers from those passages and links to the source. When it finds nothing, it says so.
5. Every question is in the log, with its sources, who could see the answer, and how long it took.

Without a model, an agent quotes the best passage. To let a model write the answer, set an OpenAI-compatible address.
The model gets only the passages from step 2. Figures and leave days never come from the model.

| Variable | Value |
|---|---|
| `BANYAN_MODEL_URL` | For example `http://127.0.0.1:11434/v1` |
| `BANYAN_MODEL_NAME` | The model's name |
| `BANYAN_MODEL_KEY` | The API key, if the server needs one |

## Load test

```bash
go run ./server/cmd/loadtest -binary target/banyan -users 1000
```

It starts the binary on a temporary sample company, puts users in channels of 50, and lets each send one message in 30
seconds. One user in ten loses the connection halfway. A run passes when 95% of the messages arrive in less than 0.5
seconds and none is lost. `-askers 50` adds people who ask an agent whose model takes 30 seconds.

When the whole company shares one IP address, set `BANYAN_RATE_LIMIT_GENERAL_PER_MINUTE=20000` on the server, as the test
does: the default allows 600 requests a minute from one address.

## Development

Needs Go 1.27, Bun 1.4 and [Just](https://just.systems/).

```bash
just setup
just dev     # http://127.0.0.1:8888
just check   # all checks
```

## Docs

- [Self-hosting with Docker](docs/self-hosting-sqlite.md)
- [Operations](docs/operations.md)
- [Public API](docs/public-api.md), [MCP server](docs/mcp.md), [chat webhooks](docs/chat-webhooks.md) and
  [task webhooks](docs/webhooks.md)

Banyan is a modified version of an open-source project under the Apache License 2.0.
