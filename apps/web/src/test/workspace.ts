import { ROLE_PERMISSIONS } from '@banyan/api/generated/rolePermissions'
import type { WorkspaceRecord, WorkspaceRole } from '@banyan/api/generated/types.gen'

/** A workspace record as the server sends it to a caller with `role`. */
export function testWorkspace(role: WorkspaceRole = 'owner', overrides: Partial<WorkspaceRecord> = {}): WorkspaceRecord {
  return { id: 'workspace-1', name: 'Banyan', role, permissions: ROLE_PERMISSIONS[role], project_permissions: [], version: 1, ...overrides }
}
