import { useEffect, useRef } from 'react'
import { NavLink, useSearchParams } from 'react-router'
import { Calendar, DocumentText, Grid as Sheet } from 'reicon-react'
import { cn } from 'cn'
import type { LibraryCell } from '@banyan/api/generated/types.gen'
import { EmptyState } from '@/components/common/EmptyState'
import { Pane, PaneHeader, PaneTitle } from '@/components/common/Pane'
import { Badge } from '@/components/ui/badge'
import { LoadingText } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { renderMarkdownBlocks } from '@/lib/markdown'
import { AUDIENCES, useLeave, useLibrary, useLibraryDocument } from '../api'

/** The files agents answer from besides the shared pages, as far as the user may read them: rows for the Docs page tree. */
export function CompanyFileList({ workspaceId }: { workspaceId: string }) {
  const documents = useLibrary(workspaceId)
  return (
    <>
      <FileLink to="/docs/files/leave" icon={Calendar} label="Leave table" />
      {documents.isPending ? <LoadingText className="p-3">Loading…</LoadingText> : null}
      {documents.isError ? <p className="m-0 p-3 text-[0.8125rem] text-destructive">The files could not be loaded.</p> : null}
      {documents.data?.map((document) => (
        <FileLink key={document.id} to={`/docs/files/${document.id}`} icon={DocumentText} label={document.title} group={AUDIENCES[document.audience]} />
      ))}
    </>
  )
}

/** One file, read-only. `?at=` marks the passage or cell of a source. */
export function CompanyFile({ workspaceId, fileId }: { workspaceId: string; fileId: string }) {
  return fileId === 'leave' ? <LeaveTable workspaceId={workspaceId} /> : <DocumentView key={fileId} workspaceId={workspaceId} documentId={fileId} />
}

function FileLink({ to, icon: Icon, label, group }: { to: string; icon: typeof DocumentText; label: string; group?: string }) {
  return (
    <NavLink to={to} role="treeitem" aria-level={2} className="flex min-h-8 items-center gap-2.5 rounded-md px-2.5 py-1 text-[0.8125rem] outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-primary/10 aria-[current=page]:font-medium aria-[current=page]:text-primary">
      <Icon className="size-4 shrink-0 opacity-80" /><span className="min-w-0 flex-1 truncate">{label}</span>
      {group ? <span className="shrink-0 text-xs font-normal text-muted-foreground">{group}</span> : null}
    </NavLink>
  )
}

const MARKED = 'bg-highlight outline-2 outline-primary'

/** Scrolls the marked passage or cell into view once it shows. */
function useMarked<T extends HTMLElement>(ready: boolean, at: string | null) {
  const ref = useRef<T>(null)
  useEffect(() => {
    if (ready) ref.current?.scrollIntoView({ block: 'center' })
  }, [ready, at])
  return ref
}

function DocumentView({ workspaceId, documentId }: { workspaceId: string; documentId: string }) {
  const document = useLibraryDocument(workspaceId, documentId)
  const at = useSearchParams()[0].get('at')
  const marked = useMarked<HTMLElement>(document.isSuccess, at)
  if (document.isPending) return <Pane><LoadingText className="p-6">Loading…</LoadingText></Pane>
  if (document.isError) return <Pane><EmptyState icon={DocumentText} title="Document not available" description="It does not exist, or you may not read it." /></Pane>
  const { title, audience, sections, cells } = document.data
  return (
    <Pane>
      <PaneHeader><PaneTitle render={<h1 />}>{title}</PaneTitle><Badge variant="outline">{AUDIENCES[audience]}</Badge></PaneHeader>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {cells.length > 0 ? <Workbook cells={cells} at={at} /> : (
          <article className="mx-auto grid max-w-2xl gap-3 px-6 py-8 text-[0.9375rem] leading-relaxed">
            {sections.map((section) => (
              <section key={section.anchor} ref={section.anchor === at ? marked : undefined} aria-current={section.anchor === at || undefined} className={cn('rounded-md px-4 py-3', section.anchor === at && MARKED)}>
                <h2 className="mb-1.5 text-base">{section.heading}</h2>
                {renderMarkdownBlocks(section.body, section.anchor)}
              </section>
            ))}
          </article>
        )}
      </div>
    </Pane>
  )
}

/** Each sheet as a table, with the row numbers and column letters of the file. */
function Workbook({ cells, at }: { cells: LibraryCell[]; at: string | null }) {
  const marked = useMarked<HTMLTableCellElement>(true, at)
  return [...new Set(cells.map((cell) => cell.sheet))].map((sheet) => {
    const own = cells.filter((cell) => cell.sheet === sheet)
    const letter = (cell: LibraryCell) => cell.ref.replace(/\d+$/, '')
    const columns = [...new Map(own.map((cell) => [letter(cell), cell.column]))]
    const rows = [...new Map(own.map((cell) => [cell.ref.replace(/^\D+/, ''), cell.row]))]
    return (
      <section key={sheet} className="px-6 py-5">
        <h2 className="mb-2 flex items-center gap-2 text-sm"><Sheet className="size-4" />{sheet}</h2>
        <div className="w-fit max-w-full overflow-hidden rounded-md border">
          <Table className="text-[0.8125rem]">
            <TableHeader>
              <TableRow>
                <TableHead className="w-10"><span className="sr-only">Row</span></TableHead>
                <TableHead className="min-w-52"><span className="sr-only">Line</span></TableHead>
                {columns.map(([column, name]) => <TableHead key={column} className="min-w-28 text-right"><span className="mr-1.5 font-normal text-muted-foreground">{column}</span>{name}</TableHead>)}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map(([row, name]) => (
                <TableRow key={row}>
                  <TableCell className="text-right text-muted-foreground tabular-nums">{row}</TableCell>
                  <TableHead scope="row">{name}</TableHead>
                  {columns.map(([column]) => {
                    const here = `${sheet}!${column}${row}` === at
                    return <TableCell key={column} ref={here ? marked : undefined} aria-current={here || undefined} className={cn('text-right tabular-nums', here && `${MARKED} font-semibold`)}>{own.find((cell) => cell.ref === column + row)?.value}</TableCell>
                  })}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </section>
    )
  })
}

function LeaveTable({ workspaceId }: { workspaceId: string }) {
  const leave = useLeave(workspaceId)
  return (
    <Pane>
      <PaneHeader><PaneTitle render={<h1 />}>Leave table</PaneTitle></PaneHeader>
      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        <p className="mt-0 mb-4 text-[0.8125rem] text-muted-foreground">You see your own leave days and those of the people you manage. HR sees everyone.</p>
        {leave.isPending ? <LoadingText>Loading…</LoadingText> : leave.isError ? <p role="alert" className="m-0 text-destructive">The leave table could not be loaded.</p> : leave.data.length === 0 ? <p className="m-0">There are no leave days to show.</p> : (
          <div className="w-fit max-w-full overflow-hidden rounded-md border">
            <Table className="text-[0.8125rem]">
              <TableHeader><TableRow><TableHead className="min-w-52">Person</TableHead>{['Granted', 'Used', 'Left'].map((name) => <TableHead key={name} className="min-w-24 text-right">{name}</TableHead>)}</TableRow></TableHeader>
              <TableBody>
                {leave.data.map((row) => (
                  <TableRow key={row.user_id} className="tabular-nums">
                    <TableHead scope="row">{row.name}</TableHead>
                    <TableCell className="text-right">{row.total_days}</TableCell>
                    <TableCell className="text-right">{row.used_days}</TableCell>
                    <TableCell className="text-right font-semibold">{row.left_days}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
    </Pane>
  )
}
