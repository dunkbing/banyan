import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiClient } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { createWorkspaceExport, listWorkspaceExports } from '@banyan/api/generated/sdk.gen'
import type { WorkspaceExport } from '@banyan/api/generated/types.gen'

const POLL_MS = 3000

/** An export of another mode than asked for must not be offered as this one. */
function checkedExport(item: WorkspaceExport, mode: WorkspaceExport['mode']) {
  if (item.mode !== mode) throw new Error('The server returned an export of another mode.')
  return item
}

export const isActiveExport = (item: WorkspaceExport) => item.status === 'queued' || item.status === 'running'

/** The workspace's exports, newest first; polls while one is being prepared. */
export function useWorkspaceExports(workspaceId: string, enabled = true, mode: WorkspaceExport['mode'] = 'full') {
  return useQuery({
    queryKey: [...queryKeys.workspaceExports(workspaceId), mode],
    enabled,
    queryFn: async () => {
      const { data } = await listWorkspaceExports({ client: apiClient, query: { mode }, path: { workspace_id: workspaceId }, throwOnError: true })
      if (!data) throw new Error('Export list response was empty.')
      return data.items.map(item => checkedExport(item, mode))
    },
    refetchInterval: (query) => (query.state.data?.some(isActiveExport) ? POLL_MS : false),
  })
}

export function useStartWorkspaceExport(workspaceId: string, mode: WorkspaceExport['mode'] = 'full') {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async () => {
      const { data } = await createWorkspaceExport({ client: apiClient, query: { mode }, path: { workspace_id: workspaceId }, throwOnError: true })
      if (!data) throw new Error('Export response was empty.')
      return checkedExport(data, mode)
    },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.workspaceExports(workspaceId) }),
  })
}
