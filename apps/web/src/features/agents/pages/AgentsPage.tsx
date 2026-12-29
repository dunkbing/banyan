import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { toast } from 'sonner'
import { Lock, Message } from 'reicon-react'
import type { Agent, AgentLogEntry } from '@banyan/api/generated/types.gen'
import { EmptyState } from '@/components/common/EmptyState'
import { RobotIcon } from '@/components/common/icons/RobotIcon'
import { Pane, PaneHeader, PaneTitle } from '@/components/common/Pane'
import { UserAvatar } from '@/components/common/UserAvatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { LoadingText } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useOpenDm } from '@/features/chat/api/mutations'
import { useTeamMembers } from '@/features/workspaces/api'
import { useCan } from '@/features/workspaces/permissions'
import { useWorkspace } from '@/features/workspaces/workspaceContext'
import { AUDIENCES, KINDS, OUTCOMES, useAgentLog, useAgents, useCreateAgent } from '../api'

export function AgentsPage() {
  const { workspace } = useWorkspace()
  const canManage = useCan('members.manage')
  const agents = useAgents(workspace.id)
  const [params, setParams] = useSearchParams()
  const [adding, setAdding] = useState(false)
  const tab = params.get('tab') === 'log' ? 'log' : 'agents'

  return (
    <Pane>
      <PaneHeader>
        <PaneTitle render={<h1 />}>Agents</PaneTitle>
        <span className="flex-1" />
        {canManage ? <Button type="button" onClick={() => setAdding(true)}>Add agent</Button> : null}
      </PaneHeader>
      <Tabs className="shrink-0 gap-0" value={tab} onValueChange={(value) => setParams(value === 'log' ? { tab: 'log' } : {}, { replace: true })}>
        <TabsList variant="line" className="min-h-10 w-full justify-start gap-1.5 border-b px-3 group-data-horizontal/tabs:h-auto">
          <TabsTrigger value="agents" className="h-7 flex-none px-2.5 text-[0.8125rem]">Agents</TabsTrigger>
          <TabsTrigger value="log" className="h-7 flex-none px-2.5 text-[0.8125rem]">Question log</TabsTrigger>
        </TabsList>
      </Tabs>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {tab === 'log' ? <QuestionLog workspaceId={workspace.id} /> : agents.isPending ? (
          <LoadingText className="p-6">Loading…</LoadingText>
        ) : agents.isError ? (
          <EmptyState icon={RobotIcon} title="Agents unavailable" description="The agents could not be loaded." action={<Button variant="outline" type="button" onClick={() => void agents.refetch()}>Retry</Button>} />
        ) : agents.data.length === 0 ? (
          <EmptyState icon={RobotIcon} title="No agents yet" description="An agent answers questions from the documents each person may read." />
        ) : (
          <ul className="m-0 list-none divide-y p-0">
            {agents.data.map((agent) => <AgentRow key={agent.id} agent={agent} />)}
          </ul>
        )}
      </div>
      {adding ? <AddAgentDialog workspaceId={workspace.id} onClose={() => setAdding(false)} /> : null}
    </Pane>
  )
}

function AgentRow({ agent }: { agent: Agent }) {
  const openDm = useOpenDm()
  const navigate = useNavigate()
  return (
    <li className="flex items-start gap-3.5 px-5 py-4 max-[599px]:flex-wrap">
      <UserAvatar user={{ name: agent.name, color: 'var(--primary)' }} size={36} />
      <div className="grid min-w-0 flex-1 gap-1">
        <h2 className="text-sm">{agent.name}</h2>
        <p className="m-0 text-[0.8125rem] text-muted-foreground">{agent.description}</p>
        <p className="m-0 mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
          <span>Owner: <span className="font-medium text-foreground">{agent.owner_name}</span></span>
          <span>Reads: {agent.audiences.map((audience) => AUDIENCES[audience]).join(', ')}</span>
        </p>
      </div>
      <Button
        variant="outline"
        type="button"
        disabled={openDm.isPending}
        onClick={() => openDm.mutate([agent.id], {
          onSuccess: (conversation) => navigate(`/chat/${conversation.id}`),
          onError: () => toast.error('The conversation could not be opened.'),
        })}
      >
        <Message /> Ask
      </Button>
    </li>
  )
}

const OUTCOME_BADGES: Record<AgentLogEntry['outcome'], 'secondary' | 'outline' | 'destructive'> = {
  pending: 'outline',
  answered: 'secondary',
  refused: 'destructive',
  not_found: 'outline',
  failed: 'destructive',
}

function QuestionLog({ workspaceId }: { workspaceId: string }) {
  const log = useAgentLog(workspaceId)
  if (log.isPending) return <LoadingText className="p-6">Loading…</LoadingText>
  if (log.isError) return <EmptyState icon={RobotIcon} title="Log unavailable" description="The questions could not be loaded." action={<Button variant="outline" type="button" onClick={() => void log.refetch()}>Retry</Button>} />
  if (log.data.length === 0) return <EmptyState icon={RobotIcon} title="No questions yet" description="Mention an agent in a channel, or send it a direct message." />
  return (
    <Table className="text-[0.8125rem]">
      <TableHeader>
        <TableRow>
          {['Time', 'Asked by', 'Agent', 'Question', 'Result', 'Seen by', 'Sources', 'Took'].map((name) => <TableHead key={name} className="first:pl-5 last:pr-5 last:text-right">{name}</TableHead>)}
        </TableRow>
      </TableHeader>
      <TableBody>
        {log.data.map((entry) => (
          <TableRow key={entry.id} className="align-top *:align-top">
            <TableCell className="pl-5 text-muted-foreground tabular-nums">{new Date(entry.created_at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}</TableCell>
            <TableCell>{entry.asker_name}</TableCell>
            <TableCell>{entry.agent_name}</TableCell>
            <TableCell className="max-w-96 min-w-52 whitespace-normal">{entry.question}</TableCell>
            <TableCell><Badge variant={OUTCOME_BADGES[entry.outcome]}>{OUTCOMES[entry.outcome]}</Badge></TableCell>
            <TableCell>{entry.visibility === 'private' ? <span className="inline-flex items-center gap-1"><Lock className="size-3.5" /> Asker only</span> : entry.visibility === 'channel' ? 'Channel' : null}</TableCell>
            <TableCell className="max-w-72 whitespace-normal">
              {entry.sources.map((source) => <Link key={source.path} to={source.path} className="block text-primary hover:underline">{source.title} · {source.place}</Link>)}
            </TableCell>
            <TableCell className="pr-5 text-right text-muted-foreground tabular-nums">{entry.duration_ms === null ? null : `${entry.duration_ms} ms`}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function AddAgentDialog({ workspaceId, onClose }: { workspaceId: string; onClose: () => void }) {
  const create = useCreateAgent(workspaceId)
  const agents = useAgents(workspaceId).data ?? []
  const people = (useTeamMembers(workspaceId).data ?? []).filter((member) => !agents.some((agent) => agent.id === member.id))
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [kind, setKind] = useState<Agent['kind']>('knowledge')
  const [ownerId, setOwnerId] = useState<string | null>(null)
  const [audiences, setAudiences] = useState<Agent['audiences']>(['general'])

  function submit(event: FormEvent) {
    event.preventDefault()
    if (ownerId) create.mutate({ name, description, kind, owner_id: ownerId, audiences }, { onSuccess: onClose })
  }

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose() }}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader><DialogTitle>Add agent</DialogTitle></DialogHeader>
        <form id="add-agent-form" className="grid gap-4" onSubmit={submit}>
          <Field><FieldLabel htmlFor="agent-name">Name</FieldLabel><Input id="agent-name" value={name} maxLength={80} onChange={(event) => setName(event.target.value)} /></Field>
          <Field><FieldLabel htmlFor="agent-description">What it helps with</FieldLabel><Input id="agent-description" value={description} maxLength={200} onChange={(event) => setDescription(event.target.value)} /></Field>
          <div className="grid grid-cols-2 gap-3">
            <Field>
              <FieldLabel htmlFor="agent-kind">Kind</FieldLabel>
              <Select items={KINDS} value={kind} onValueChange={(value) => { if (value) setKind(value) }}>
                <SelectTrigger id="agent-kind"><SelectValue /></SelectTrigger>
                <SelectContent>{Object.entries(KINDS).map(([value, label]) => <SelectItem key={value} value={value}>{label}</SelectItem>)}</SelectContent>
              </Select>
            </Field>
            <Field>
              <FieldLabel htmlFor="agent-owner">Owner</FieldLabel>
              <Select items={people.map((person) => ({ value: person.id, label: person.name }))} value={ownerId} onValueChange={setOwnerId}>
                <SelectTrigger id="agent-owner"><SelectValue placeholder="Choose a person" /></SelectTrigger>
                <SelectContent>{people.map((person) => <SelectItem key={person.id} value={person.id}>{person.name}</SelectItem>)}</SelectContent>
              </Select>
            </Field>
          </div>
          <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">Documents it may read</legend>
            <div className="flex flex-wrap gap-4">
              {(Object.keys(AUDIENCES) as Agent['audiences']).map((audience) => (
                <Label key={audience} className="flex items-center gap-2 font-normal">
                  <Checkbox checked={audiences.includes(audience)} onCheckedChange={(checked) => setAudiences((list) => checked ? [...list, audience] : list.filter((item) => item !== audience))} />
                  {AUDIENCES[audience]}
                </Label>
              ))}
            </div>
            <p className="m-0 text-xs text-muted-foreground">Each person still gets answers only from documents they may read themselves.</p>
          </fieldset>
          {create.isError ? <p className="m-0 text-destructive" role="alert">The agent could not be added. Check the fields and try again.</p> : null}
        </form>
        <DialogFooter>
          <Button variant="outline" type="button" onClick={onClose}>Cancel</Button>
          <Button type="submit" form="add-agent-form" disabled={create.isPending || !name.trim() || !ownerId || audiences.length === 0}>Add agent</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
