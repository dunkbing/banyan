-- Agents answer questions in chat. Each one is an ordinary member account, so channels invite and remove it like a
-- person. The gateway (server/internal/agents) decides what an agent may read and where its answer goes.
CREATE TABLE agents (
    user_id TEXT PRIMARY KEY REFERENCES users(id),
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('knowledge', 'hr', 'finance')),
    description TEXT NOT NULL,
    -- The person who answers for this agent.
    owner_id TEXT NOT NULL REFERENCES users(id),
    -- JSON list: the most this agent may read, whoever asks.
    audiences TEXT NOT NULL CHECK (json_valid(audiences)),
    created_at INTEGER NOT NULL
);
CREATE INDEX agents_workspace ON agents (workspace_id);

-- Who may read documents beyond 'general', which every member but guests may read.
CREATE TABLE agent_grants (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id),
    audience TEXT NOT NULL CHECK (audience IN ('hr', 'finance', 'board')),
    PRIMARY KEY (workspace_id, user_id, audience)
);

CREATE TABLE agent_documents (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    audience TEXT NOT NULL CHECK (audience IN ('general', 'hr', 'finance', 'board')),
    path TEXT NOT NULL,
    title TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (workspace_id, path)
);

-- A section of a text document.
CREATE TABLE agent_passages (
    id INTEGER PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES agent_documents(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    heading TEXT NOT NULL,
    body TEXT NOT NULL
);
CREATE INDEX agent_passages_document ON agent_passages (document_id, position);

-- rowid is agent_passages.id; the text is folded by the server (lower case, no diacritics).
CREATE VIRTUAL TABLE agent_passage_search USING fts5(text, tokenize = 'porter unicode61');
CREATE TRIGGER agent_passages_unindex AFTER DELETE ON agent_passages BEGIN
    DELETE FROM agent_passage_search WHERE rowid = old.id;
END;

-- A cell of a spreadsheet document.
CREATE TABLE agent_cells (
    document_id TEXT NOT NULL REFERENCES agent_documents(id) ON DELETE CASCADE,
    sheet TEXT NOT NULL,
    ref TEXT NOT NULL,
    row_index INTEGER NOT NULL,
    column_index INTEGER NOT NULL,
    row_label TEXT NOT NULL,
    column_label TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (document_id, sheet, ref)
);

CREATE TABLE agent_leave (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id),
    manager_id TEXT REFERENCES users(id),
    total_days REAL NOT NULL,
    used_days REAL NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
);

-- Every question an agent got. A 'pending' row is also the work queue: the server finishes it after a restart.
CREATE TABLE agent_log (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    agent_id TEXT NOT NULL REFERENCES agents(user_id) ON DELETE CASCADE,
    asker_id TEXT NOT NULL REFERENCES users(id),
    -- Null for a question through the API without a conversation.
    conversation_id TEXT,
    message_id TEXT,
    thread_root_id TEXT,
    question TEXT NOT NULL,
    outcome TEXT NOT NULL DEFAULT 'pending'
        CHECK (outcome IN ('pending', 'answered', 'refused', 'not_found', 'failed')),
    visibility TEXT CHECK (visibility IN ('channel', 'private')),
    sources TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(sources)),
    duration_ms INTEGER,
    created_at INTEGER NOT NULL
);
CREATE INDEX agent_log_workspace ON agent_log (workspace_id, id);
CREATE INDEX agent_log_pending ON agent_log (id) WHERE outcome = 'pending';
