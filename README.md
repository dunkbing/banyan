# Banyan

A self-hosted workspace with chat, tasks and docs, where people and AI agents work together. It runs as one binary and
keeps its data in one SQLite file.

Agents answer from the company's documents, link to the source, and use only what the person asking may read.

## Try it

Needs Go 1.27, Bun 1.4 and Make.

```bash
make setup
make build
make demo    # http://127.0.0.1:8080
```

This starts a sample company. Sign in as `director@minhan.example` or `sales@minhan.example`, password `password`, and
ask in a channel or a direct message:

- `@Knowledge Agent How do I submit an expense claim?`
- `@HR Agent How many leave days do I have left?`
- `@Finance Agent What was the revenue in Q3?` (the director gets the figure, sales does not)

## Use an AI model

Without a model, an agent quotes the best passage. To let a model write the answers, set an OpenAI-compatible address in
`BANYAN_MODEL_URL` and the model in `BANYAN_MODEL_NAME`. Set `BANYAN_MODEL_KEY` if the server needs a key.

## Development

```bash
make dev     # http://127.0.0.1:8888
make check   # all checks
```

## Docs

[Self-hosting](docs/self-hosting-sqlite.md) · [Operations](docs/operations.md) · [Public API](docs/public-api.md) ·
[MCP](docs/mcp.md) · [Chat webhooks](docs/chat-webhooks.md) · [Task webhooks](docs/webhooks.md)

## License

[Apache 2.0](LICENSE). Banyan is a modified version of an open-source project under the same license.
