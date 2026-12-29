import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiClient } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { createAgent, getLibraryDocument, listAgentLog, listAgents, listLibrary, listLibraryLeave } from '@banyan/api/generated/sdk.gen'
import type { Agent, AgentLogEntry, NewAgent } from '@banyan/api/generated/types.gen'

type Audience = Agent['audiences'][number]

export const AUDIENCES: Record<Audience, string> = { general: 'General', hr: 'HR', finance: 'Finance', board: 'Board' }
export const KINDS: Record<Agent['kind'], string> = { knowledge: 'Knowledge', hr: 'HR', finance: 'Finance' }
export const OUTCOMES: Record<AgentLogEntry['outcome'], string> = {
  pending: 'Pending',
  answered: 'Answered',
  refused: 'Refused',
  not_found: 'Not found',
  failed: 'Failed',
}

export const useAgents = (workspaceId: string) => useQuery(agentsQuery(workspaceId))

export function agentsQuery(workspaceId: string) {
  return queryOptions({
    queryKey: queryKeys.agents(workspaceId),
    queryFn: async () => (await listAgents({ client: apiClient, path: { workspace_id: workspaceId }, throwOnError: true })).data,
  })
}

/** The newest 50 questions the user may see: their own, those to agents they own, and all of them for admins. */
export function useAgentLog(workspaceId: string) {
  return useQuery({
    queryKey: queryKeys.agentLog(workspaceId),
    queryFn: async () => (await listAgentLog({ client: apiClient, path: { workspace_id: workspaceId }, throwOnError: true })).data,
    refetchOnMount: 'always',
  })
}

export function useCreateAgent(workspaceId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: NewAgent) => createAgent({ client: apiClient, path: { workspace_id: workspaceId }, body, throwOnError: true }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.agents(workspaceId) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.members(workspaceId) })
    },
  })
}

export const useLibrary = (workspaceId: string) => useQuery(libraryQuery(workspaceId))

export function libraryQuery(workspaceId: string) {
  return queryOptions({
    queryKey: queryKeys.library(workspaceId),
    queryFn: async () => (await listLibrary({ client: apiClient, path: { workspace_id: workspaceId }, throwOnError: true })).data,
  })
}

export function useLibraryDocument(workspaceId: string, documentId: string) {
  return useQuery({
    queryKey: queryKeys.library(workspaceId, documentId),
    queryFn: async () => (await getLibraryDocument({ client: apiClient, path: { workspace_id: workspaceId, document_id: documentId }, throwOnError: true })).data,
    retry: false,
  })
}

/** The leave rows the user may see: their own, their reports', and all of them for HR. */
export const useLeave = (workspaceId: string) => useQuery(leaveQuery(workspaceId))

export function leaveQuery(workspaceId: string) {
  return queryOptions({
    queryKey: queryKeys.library(workspaceId, 'leave'),
    queryFn: async () => (await listLibraryLeave({ client: apiClient, path: { workspace_id: workspaceId }, throwOnError: true })).data,
  })
}
