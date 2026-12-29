-- Banyan imports: one row per import of another Banyan workspace's export archive, pulled from the
-- other instance with an export API token (`source_kind` 'url') or uploaded as a ZIP ('upload').
-- The token is kept only as ChaCha20-Poly1305 ciphertext under the app key while the import can
-- still use it; a final state has no token (enforced by a CHECK). The archive is stored like an
-- Obsidian upload (`archive_location`, key `imports/{workspace_id}/{id}.zip`) until a final state.
-- `mode` is the archive's mode: 'full' (owners and admins of this workspace) or 'personal' (any
-- member but a guest; only private pages, private channels and DMs land in the importer's
-- account). An import belongs to its creator: it goes with the user and with the workspace.
CREATE TABLE banyan_imports (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN (
        'scanning', 'ready', 'queued', 'importing', 'completed', 'failed', 'cancelled', 'expired'
    )),
    -- While scanning: where the fetch is.
    phase TEXT CHECK (phase IN ('exporting', 'downloading', 'reading')),
    mode TEXT CHECK (mode IN ('full', 'personal')),
    source_kind TEXT NOT NULL CHECK (source_kind IN ('url', 'upload')),
    source_url TEXT,
    -- From manifest.json, once read; the dedupe key of `banyan_import_links`.
    source_workspace_id TEXT,
    source_workspace_name TEXT,
    exported_by_email TEXT,
    token_ciphertext BLOB,
    remote_export_id TEXT,
    archive_location TEXT CHECK (archive_location IN ('local', 'bucket', 'workspace_bucket')),
    archive_bytes INTEGER NOT NULL DEFAULT 0 CHECK (archive_bytes >= 0),
    tree_json TEXT,
    selection_json TEXT,
    total INTEGER NOT NULL DEFAULT 0 CHECK (total >= 0),
    done INTEGER NOT NULL DEFAULT 0 CHECK (done >= 0),
    failed INTEGER NOT NULL DEFAULT 0 CHECK (failed >= 0),
    report_json TEXT,
    error TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK (token_ciphertext IS NULL OR status IN ('scanning', 'ready', 'queued', 'importing'))
);

CREATE INDEX banyan_imports_user ON banyan_imports (user_id, workspace_id, created_at);
CREATE INDEX banyan_imports_workspace ON banyan_imports (workspace_id);
CREATE INDEX banyan_imports_status ON banyan_imports (status, updated_at);

-- The import plan, written by the import job from the archive and the selection: teamspaces,
-- projects, tasks (parents before sub-tasks), pages (parents first) and channels, in `position`
-- order. `source_id` is the record's id in the source workspace; `path` the archive entry that
-- holds it. `banyan_id` is the Banyan id chosen before the row is created, so a restarted import
-- finds what it already made; it is a record, not a reference.
-- `state`: pending -> created (Banyan row exists) -> filled | failed.
CREATE TABLE banyan_import_items (
    import_id TEXT NOT NULL REFERENCES banyan_imports(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('teamspace', 'project', 'task', 'page', 'channel')),
    source_id TEXT NOT NULL,
    parent_id TEXT,
    path TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL CHECK (position >= 0),
    title TEXT NOT NULL DEFAULT '',
    banyan_id TEXT,
    state TEXT NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending', 'created', 'filled', 'failed')),
    error TEXT,
    PRIMARY KEY (import_id, kind, source_id),
    UNIQUE (import_id, position)
);

-- What every Banyan import into this workspace created for a record of a source workspace, so a
-- second import of the same source (a URL fetch or a ZIP upload, in any order) reuses the row
-- instead of making a second one. `scope` is '' for full imports and the importer's user id for
-- personal imports: the source ids come from the archive, which a personal importer controls,
-- so a personal import may only reuse its own rows, and reads scope '' only to leave alone what
-- a full import created. `banyan_id` is a record, not a reference: the row may be deleted later,
-- and the importer then creates it again.
CREATE TABLE banyan_import_links (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source_workspace_id TEXT NOT NULL,
    scope TEXT NOT NULL,
    kind TEXT NOT NULL,
    source_id TEXT NOT NULL,
    banyan_id TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (workspace_id, source_workspace_id, scope, kind, source_id)
);
