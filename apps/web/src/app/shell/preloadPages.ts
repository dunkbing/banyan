import type { QueryClient } from '@tanstack/react-query'
import { agentsQuery, leaveQuery, libraryQuery } from '@/features/agents/api'
import { pageTreeQueryOptions } from '@/features/docs/api/pages'
import { teamspacesQueryOptions } from '@/features/docs/api/teamspaces'
import { labelsQueryOptions } from '@/features/tasks/api/labels'
import { viewPreferenceQueryOptions } from '@/features/views/api/views'
import { membersQueryOptions } from '@/features/workspaces/api'

/** Loads what Agents, Docs and Tasks show first, so opening them from the sidebar does not start with a blank page. */
export function preloadPages(queryClient: QueryClient, workspaceId: string) {
  void queryClient.prefetchQuery(agentsQuery(workspaceId))
  void queryClient.prefetchQuery(pageTreeQueryOptions(workspaceId))
  void queryClient.prefetchQuery(teamspacesQueryOptions(workspaceId))
  void queryClient.prefetchQuery(libraryQuery(workspaceId))
  void queryClient.prefetchQuery(leaveQuery(workspaceId))
  void queryClient.prefetchQuery(labelsQueryOptions(workspaceId))
  void queryClient.prefetchQuery(membersQueryOptions(workspaceId))
  void queryClient.prefetchQuery(viewPreferenceQueryOptions(workspaceId, 'all'))
}
