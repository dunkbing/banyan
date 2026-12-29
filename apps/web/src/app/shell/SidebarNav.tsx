import { Kbd } from '@/components/ui/kbd'
import { shortcutText } from '@/shortcuts/shortcutText'
import { useBindings } from '@/shortcuts/useCommand'
import { createContext, Fragment, useContext, useState, type ComponentType, type ReactNode } from 'react'
import { Link, useLocation, useMatch, useNavigate, useResolvedPath, type LinkProps } from 'react-router'
import { cva, type VariantProps } from 'class-variance-authority'
import { Calendar, ChevronDown, CalendarTick, Danger, SecurityUser, Home2 as Home, Layer, Message as MessageSquare, DocumentText as FileText, Search4 as Search, Setting2 as Settings, Sms as Mail, Star, TaskSquare as SquareCheck, Timer, Folder, Add as Plus, Trash, Monitor } from 'reicon-react'
import { cn } from 'cn'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { Tip } from '@/components/common/Tip'
import { ProjectMark } from '@/components/common/ProjectMark'
import { useQuery } from '@tanstack/react-query'
import { useProjectOrder, useProjects, useSetProjectOrder } from '@/features/tasks/api/projects'
import { moveProject, orderProjects } from '@banyan/api/projectOrder'
import type { ProjectRecord } from '@banyan/api/generated/types.gen'
import { ProjectLock } from '@/features/tasks/components/ProjectLock'
import { useGithubWorkspaceSettings } from '@/features/tasks/api/github'
import { RobotIcon } from '@/components/common/icons/RobotIcon'
import { ProviderMark } from '@/components/common/icons/ProviderMark'
import { NewProjectModal } from '@/features/tasks/components/NewProjectModal'
import { savedViewsQueryOptions } from '@/features/views/api/views'
import { WorkspaceContext } from '@/features/workspaces/workspaceContext'
import { useCustomPages } from '@/features/pages/api'
import { useIsGuest } from '@/features/workspaces/permissions'
import { useAdminAlerts } from '@/features/admin/api'
import { phonePath, useAdminLimitsItems, useSettingsArea, type SettingsAreaName } from '@/features/settings/settingsNav'
import { useIsPhone } from '@/features/chat/pages/useChatViewport'
import { chatEnabled, demo, docsHidden } from './productNavigation'
import { hostsPageList, isTasksPath, sidebarAreaOf, type SidebarArea } from './sidebarSlot'
import { projectSettingsGroups, projectSettingsPath, projectSettingsProjectOf } from '@/features/tasks/projectSettingsNav'

const WORKSPACE_LINKS = [
  { to: '/', label: 'Home', icon: Home, enabled: true },
  { to: '/chat', label: 'Chat', icon: MessageSquare, enabled: false },
  { to: '/agents', label: 'Agents', icon: RobotIcon, enabled: true },
  { to: '/tasks', label: 'Tasks', icon: SquareCheck, enabled: true },
  { to: '/docs', label: 'Docs', icon: FileText, enabled: true },
  { to: '/mail', label: 'Mail', icon: Mail, enabled: true },
].filter((link) => !(docsHidden && link.to === '/docs'))

// Tile navigation (the 3D style): the row never fills; the icon sits in a raised tile and the current row's is tinted.
// The Flat style (Account settings → Appearance) drops the tile: plain rows, and a filled row for the current page.
export const sidebarNavItemClass =
  'group/nav-item relative flex h-9 w-full min-w-0 shrink-0 items-center justify-start gap-2.5 overflow-hidden pr-2.5 pl-1 text-left text-[0.8125rem] font-medium whitespace-nowrap text-sidebar-nav transition-colors duration-120 outline-none hover:text-sidebar-nav-active focus-visible:text-sidebar-nav-active data-[active=true]:text-sidebar-nav-active '
    + 'flat:h-8 flat:rounded-md flat:pl-2.5 flat:hover:not-disabled:bg-sidebar-accent/60 flat:data-[active=true]:bg-primary/12 flat:data-[active=true]:text-primary '
    // the rail: the icon above a small label
    + 'group-data-[rail=true]/sidebar-nav:h-13 group-data-[rail=true]/sidebar-nav:flex-col group-data-[rail=true]/sidebar-nav:justify-center group-data-[rail=true]/sidebar-nav:gap-1 group-data-[rail=true]/sidebar-nav:px-0.5 group-data-[rail=true]/sidebar-nav:text-[0.6875rem] group-data-[rail=true]/sidebar-nav:leading-4 '
    // the rail does not scroll, so its items move closer in a low window
    + '[@media(max-height:719px)]:group-data-[rail=true]/sidebar-nav:h-9! [@media(max-height:719px)]:group-data-[rail=true]/sidebar-nav:gap-0! [@media(max-height:719px)]:group-data-[rail=true]/sidebar-nav:leading-3.5!'

const sidebarNavTileVariants = cva(
  // 30px: a 16px icon, 6px padding and a 1px border, resting on a 2px ledge
  'box-content flex size-4 shrink-0 items-center justify-center rounded-lg border border-black/9 bg-neutral-50 p-1.5 shadow-[0_2px_0_var(--tile-depth)] transition-[translate,box-shadow,border-color,background-color] duration-80 [--tile-depth:rgb(0_0_0/0.22)] group-hover/nav-item:-translate-y-px group-hover/nav-item:border-black/18 group-hover/nav-item:bg-white group-hover/nav-item:shadow-[0_3px_0_var(--tile-depth)] group-active/nav-item:translate-y-0.5 group-active/nav-item:shadow-none group-disabled/nav-item:translate-y-0 group-disabled/nav-item:border-black/9 group-disabled/nav-item:bg-neutral-50 group-disabled/nav-item:shadow-[0_2px_0_var(--tile-depth)] dark:[--tile-depth:rgb(255_255_255/0.05)] [&_svg]:size-4 '
    // current: an accent-edged white tile in light mode, the accent gradient tile in dark mode (no glow: the row clips it)
    + 'group-data-[active=true]/nav-item:border-primary/45 group-data-[active=true]/nav-item:bg-white group-data-[active=true]/nav-item:text-primary group-data-[active=true]/nav-item:[--tile-depth:color-mix(in_oklab,var(--primary)_45%,transparent)] dark:group-data-[active=true]/nav-item:border-[color-mix(in_oklab,var(--primary),white_25%)] dark:group-data-[active=true]/nav-item:bg-primary dark:group-data-[active=true]/nav-item:bg-linear-to-b dark:group-data-[active=true]/nav-item:from-[color-mix(in_oklab,var(--primary),white_6%)] dark:group-data-[active=true]/nav-item:to-[color-mix(in_oklab,var(--primary),black_18%)] dark:group-data-[active=true]/nav-item:text-white dark:group-data-[active=true]/nav-item:[--tile-depth:color-mix(in_oklab,var(--primary),black_40%)] '
    // Flat: only the icon, in the row's colour (important: the tile's state classes are more specific)
    + 'flat:translate-y-0! flat:border-0! flat:bg-transparent! flat:bg-none! flat:p-0! flat:text-current! flat:shadow-none! flat:size-[18px] flat:[&_svg]:size-[18px]! flat:[&_svg]:opacity-90',
  {
    variants: {
      tone: {
        brand: 'dark:group-not-data-[active=true]/nav-item:border-sidebar-tint/13 dark:group-not-data-[active=true]/nav-item:bg-primary/7 dark:group-not-data-[active=true]/nav-item:text-sidebar-tint-foreground dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:border-white/14 dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:bg-white/6 dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:text-white dark:group-disabled/nav-item:border-sidebar-tint/13! dark:group-disabled/nav-item:bg-primary/7! dark:group-disabled/nav-item:text-sidebar-tint-foreground!',
        // Admin is not a workspace app: a neutral tile unless it is the current page
        neutral: 'dark:group-not-data-[active=true]/nav-item:border-white/7 dark:group-not-data-[active=true]/nav-item:bg-white/3 dark:group-not-data-[active=true]/nav-item:text-[oklch(0.72_0_0)] dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:border-white/14 dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:bg-white/6 dark:group-not-data-[active=true]/nav-item:group-hover/nav-item:text-white',
      },
    },
    defaultVariants: { tone: 'brand' },
  },
)

/** The 3D icon tile: it lifts on hover, sinks on press, and turns accent on the current row. `children` replaces the icon. */
export function SidebarNavTile({ icon: Icon, tone, children }: { icon?: SidebarNavIcon; children?: ReactNode } & VariantProps<typeof sidebarNavTileVariants>) {
  return (
    <span data-slot="sidebar-nav-tile" className={sidebarNavTileVariants({ tone })}>
      {Icon ? <Icon /> : children}
    </span>
  )
}

/** The items show in the desktop rail, not in a list. */
const InRail = createContext(false)

/** Installation admins only, self-hosted or Banyan Cloud: open instance problems. Opens Admin → Alerts. */
function AdminAlertsItem({ onNavigate }: { onNavigate?: () => void }) {
  const count = useAdminAlerts(true).data?.length ?? 0
  if (count === 0) return null
  const label = count === 1 ? '1 alert' : `${count} alerts`
  return (
    // red on a red row, so an admin notices it
    <Link
      to="/admin/alerts"
      data-slot="sidebar-nav-item"
      className={cn(sidebarNavItemClass, 'mt-1 rounded-md bg-destructive/10! pl-1 text-destructive! inset-ring inset-ring-destructive/30 hover:bg-destructive/16! flat:pl-1')}
      onClick={onNavigate}
    >
      <SidebarNavTile tone="neutral"><Danger className="text-destructive" /></SidebarNavTile>
      <SidebarNavLabel>{label}</SidebarNavLabel>
    </Link>
  )
}

type SidebarNavIcon = ComponentType<{ className?: string }>

function SidebarNavLabel({ children }: { children: ReactNode }) {
  return <span data-slot="sidebar-nav-label" className="min-w-0 flex-1 truncate group-data-[rail=true]/sidebar-nav:max-w-full group-data-[rail=true]/sidebar-nav:flex-none">{children}</span>
}

/** A sidebar link. Active when the route matches `to` (like NavLink), unless `active` says otherwise. */
function SidebarNavItem({
  to,
  end = false,
  icon: Icon,
  label,
  'aria-label': ariaLabel = label,
  active,
  badge = 0,
  unread = false,
  tone,
  className,
  trailing,
  ...props
}: Omit<LinkProps, 'className' | 'children' | 'title'> & VariantProps<typeof sidebarNavTileVariants> & {
  className?: string
  end?: boolean
  icon: SidebarNavIcon
  label: string
  active?: boolean
  /** A count of things that wait for the user. Nothing shows for 0. */
  badge?: number
  /** Something waits for the user, but there is no count: a dot shows. */
  unread?: boolean
  /** A mark right after the label, hidden in the rail. */
  trailing?: ReactNode
}) {
  const match = useMatch({ path: useResolvedPath(to).pathname, end })
  const isActive = active ?? match !== null
  const name = badge > 0 ? `${ariaLabel}, ${badge} unread` : unread ? `${ariaLabel}, unread` : ariaLabel
  return (
    <Link
      data-slot="sidebar-nav-item"
      data-active={isActive}
      aria-current={isActive ? 'page' : undefined}
      aria-label={name}
      className={cn(sidebarNavItemClass, className)}
      to={to}
      {...props}
    >
      <SidebarNavTile icon={Icon} tone={tone} />
      <SidebarNavLabel>{label}</SidebarNavLabel>
      {trailing ? <span aria-hidden="true" className="flex shrink-0 group-data-[rail=true]/sidebar-nav:hidden">{trailing}</span> : null}
      {badge > 0 ? (
        <span
          data-slot="sidebar-nav-badge"
          aria-hidden="true"
          className="inline-flex h-4 min-w-4 shrink-0 items-center justify-center rounded-full bg-primary px-1 text-[0.625rem] leading-none font-semibold text-primary-foreground tabular-nums group-data-[rail=true]/sidebar-nav:absolute group-data-[rail=true]/sidebar-nav:top-1 group-data-[rail=true]/sidebar-nav:right-2"
        >
          {badge > 99 ? '99+' : badge}
        </span>
      ) : unread ? (
        <span
          data-slot="sidebar-nav-dot"
          aria-hidden="true"
          className="mr-1 size-2 shrink-0 rounded-full bg-primary group-data-[rail=true]/sidebar-nav:absolute group-data-[rail=true]/sidebar-nav:top-1.5 group-data-[rail=true]/sidebar-nav:right-3.5 group-data-[rail=true]/sidebar-nav:mr-0"
        />
      ) : null}
    </Link>
  )
}

/** A small "Beta" pill after a sidebar label. */
function BetaMark() {
  return <span className="rounded-sm bg-primary/10 px-1 py-px text-[0.625rem] leading-3.5 font-semibold text-primary">Beta</span>
}

/** A product area that is not built yet: shown, but disabled. */
function SidebarNavComingSoon({ icon: Icon, label }: { icon: SidebarNavIcon; label: string }) {
  const rail = useContext(InRail)
  return (
    <Tip label={rail ? `${label} — Coming soon` : undefined} side="right">
      <Button
        data-slot="sidebar-nav-item"
        variant="ghost"
        className={cn(sidebarNavItemClass, 'rounded-none border-0 hover:bg-transparent hover:text-sidebar-nav disabled:pointer-events-auto disabled:cursor-not-allowed disabled:opacity-[0.48] dark:hover:bg-transparent')}
        disabled
      >
        <SidebarNavTile icon={Icon} />
        <SidebarNavLabel>{label}</SidebarNavLabel>
        <span className="ml-auto text-[0.625rem] text-muted-foreground/70 group-data-[rail=true]/sidebar-nav:hidden">Coming soon</span>
      </Button>
    </Tip>
  )
}

function SidebarSection({ label }: { label: string }) {
  if (useContext(InRail)) return <Separator className="mx-2.5 my-2 bg-black/8 data-horizontal:w-auto dark:bg-sidebar-tint/10" aria-hidden="true" />
  return (
    // A section header: Title Case in light, small mono capitals in dark.
    <div className="mt-3 px-2.5 py-1 text-[0.6875rem] leading-4 font-medium text-sidebar-nav-muted select-none dark:font-mono dark:text-[0.65625rem] dark:tracking-[0.08em] dark:uppercase">
      {label}
    </div>
  )
}

const PAGE_LIST_TITLES: Record<string, string> = { docs: 'Docs', chat: 'Chat', mail: 'Mail' }

const pageListTitle = (pathname: string) => PAGE_LIST_TITLES[pathname.split('/')[1]]

/** The task pages ("presets") of the URL's `view`, as the old Personal section listed them. */
const TASK_PRESETS = [
  { view: 'mine', label: 'My tasks', icon: SquareCheck },
  { view: 'current_week', label: 'This week', icon: Calendar },
  { view: 'my_week', label: 'My week', icon: CalendarTick },
  { view: 'overdue', label: 'Overdue', icon: Danger },
  { view: 'due_soon', label: 'Due soon', icon: Timer },
] as const

// One icon component per colour and image, so a project's tile keeps its identity between renders.
const projectIcons = new Map<string, SidebarNavIcon>()
function projectIcon({ color, icon_url }: Pick<ProjectRecord, 'color' | 'icon_url'>): SidebarNavIcon {
  const key = icon_url ?? color
  let icon = projectIcons.get(key)
  if (!icon) {
    icon = ({ className }) => <ProjectMark project={{ color, icon_url }} className={cn('size-2.5 rounded-[3px]', className)} />
    projectIcons.set(key, icon)
  }
  return icon
}

// One icon component per emoji, so a custom page's tile keeps its identity between renders.
const emojiIcons = new Map<string, SidebarNavIcon>()
function emojiIcon(emoji: string | null): SidebarNavIcon {
  if (!emoji) return Monitor
  let icon = emojiIcons.get(emoji)
  if (!icon) {
    icon = ({ className }) => <span aria-hidden="true" className={cn('text-sm leading-none', className)}>{emoji}</span>
    emojiIcons.set(emoji, icon)
  }
  return icon
}

/** The workspace's custom pages (#94), below the built-in apps. Nothing shows while there are none. */
function CustomPageLinks({ onNavigate }: { onNavigate?: () => void }) {
  const workspaceId = useContext(WorkspaceContext)?.workspace.id
  return workspaceId ? <CustomPageList workspaceId={workspaceId} onNavigate={onNavigate} /> : null
}

function CustomPageList({ workspaceId, onNavigate }: { workspaceId: string; onNavigate?: () => void }) {
  const rail = useContext(InRail)
  const pages = useCustomPages(workspaceId).data?.items ?? []
  if (pages.length === 0) return null
  return (
    <>
      <SidebarSection label="Pages" />
      {/* any number of pages: in the rail only this group scrolls, and only when it does not fit */}
      <div className={cn('flex flex-col gap-0.5', rail && 'min-h-0 overflow-y-auto overscroll-contain [scrollbar-width:none]')}>
        {pages.map((page) => (
          // the rail cuts a long name short
          <Tip key={page.id} label={rail ? page.name : undefined} side="right">
            <SidebarNavItem to={`/pages/${page.slug}`} icon={emojiIcon(page.icon)} label={page.name} onClick={onNavigate} />
          </Tip>
        ))}
      </div>
    </>
  )
}

/**
 * The Tasks area: Views, the task pages, the projects and favourite views, as sidebar links.
 */
function TasksAreaNav({ onNavigate, onBack }: AreaNavProps) {
  const location = useLocation()
  const params = new URLSearchParams(location.search)
  const view = params.get('view')
  const project = params.get('project')
  const onTasks = location.pathname === '/tasks'
  const navigate = useNavigate()
  const [creating, setCreating] = useState(false)
  const workspaceId = useContext(WorkspaceContext)?.workspace.id ?? ''
  const projectList = useProjects(workspaceId, workspaceId !== '')
  const projects = orderProjects(projectList.data ?? [], useProjectOrder(workspaceId, workspaceId !== '').data ?? [])
  const favorites = (useQuery({ ...savedViewsQueryOptions(workspaceId), enabled: workspaceId !== '' }).data ?? [])
    .filter((saved) => saved.is_favorite)
    .sort((a, b) => (a.favorite_position ?? 0) - (b.favorite_position ?? 0))

  const tasksPath = (next: { view?: string | null; project?: string | null }) => {
    const query = new URLSearchParams()
    const nextProject = next.project === undefined ? project : next.project
    const nextView = next.view === undefined ? view : next.view
    if (nextProject) query.set('project', nextProject)
    if (nextView) query.set('view', nextView)
    return `/tasks${query.size > 0 ? `?${query}` : ''}`
  }

  return (
    <>
      <AreaTitle label="Tasks" onBack={onBack} />
      <SidebarNavItem to={tasksPath({ view: null })} active={onTasks && !view} icon={SquareCheck} label="All tasks" onClick={onNavigate} />
      <SidebarNavItem to="/views" end icon={Layer} label="Views" aria-label="Task views" onClick={onNavigate} />
      <SidebarSection label="My work" />
      {TASK_PRESETS.map((preset) => (
        <SidebarNavItem key={preset.view} to={tasksPath({ view: preset.view })} active={onTasks && view === preset.view} icon={preset.icon} label={preset.label} onClick={onNavigate} />
      ))}
      {projects.length > 0 ? (
        <>
          <SidebarSection label="Projects" />
          <SidebarNavItem to={tasksPath({ project: null })} active={onTasks && !project} icon={Folder} label="All projects" onClick={onNavigate} />
          <ProjectLinks workspaceId={workspaceId} projects={projects} selected={onTasks ? project : null} pathOf={(id) => tasksPath({ project: id })} onNavigate={onNavigate} />
        </>
      ) : <SidebarSection label="Projects" />}
      {/* below the projects: it waits for them, so it does not jump down */}
      {projectList.isLoading ? null : (
        <button type="button" data-slot="sidebar-nav-item" className={sidebarNavItemClass} onClick={() => setCreating(true)}>
          <SidebarNavTile icon={Plus} />
          <SidebarNavLabel>New project</SidebarNavLabel>
        </button>
      )}
      {creating ? (
        <NewProjectModal
          onClose={() => setCreating(false)}
          onCreated={(created) => {
            setCreating(false)
            onNavigate?.()
            navigate(tasksPath({ project: created.id }))
          }}
        />
      ) : null}
      {favorites.length > 0 ? (
        <>
          <SidebarSection label="Favorite views" />
          {favorites.map((saved) => (
            <SidebarNavItem key={saved.id} to={`/views/${saved.id}`} icon={Star} label={saved.name} onClick={onNavigate} />
          ))}
        </>
      ) : null}
      {/* at the bottom, like the Docs trash */}
      <div className="flex-1" aria-hidden="true" />
      <SidebarNavItem to="/tasks-trash" icon={Trash} label="Trash" aria-label="Task trash" onClick={onNavigate} />
    </>
  )
}

/**
 * The project links in the member's own order. A row drags to a new place, or moves with Alt+Arrow when its link has
 * focus; the order saves for this member only.
 */
function ProjectLinks({ workspaceId, projects, selected, pathOf, onNavigate }: {
  workspaceId: string
  projects: ProjectRecord[]
  selected: string | null
  pathOf: (projectId: string) => string
  onNavigate?: () => void
}) {
  const setOrder = useSetProjectOrder(workspaceId)
  // projects with a GitHub repository get a link to their pull requests
  const withPulls = new Set(useGithubWorkspaceSettings(workspaceId, workspaceId !== '' && projects.length > 0).data?.connected_projects ?? [])
  const [dragId, setDragId] = useState<string | null>(null)
  const [overId, setOverId] = useState<string | null>(null)
  const ids = projects.map((item) => item.id)
  const move = (id: string, to: number) => {
    const next = moveProject(ids, id, to)
    if (next) setOrder.mutate(next)
  }
  const endDrag = () => {
    setDragId(null)
    setOverId(null)
  }

  return projects.map((item, index) => {
    const target = overId === item.id && dragId !== null && dragId !== item.id
    return (
      <div
        key={item.id}
        // the dragged row fades and stays mounted (a drag cancels if its source leaves the DOM); a 2px accent line marks the drop
        className="group/project relative data-[dragging=true]:opacity-50 data-[drop-target=true]:before:absolute data-[drop-target=true]:before:inset-x-2 data-[drop-target=true]:before:z-10 data-[drop-target=true]:before:h-0.5 data-[drop-target=true]:before:rounded-full data-[drop-target=true]:before:bg-primary data-[drop-edge=before]:before:-top-px data-[drop-edge=after]:before:-bottom-px"
        draggable
        data-dragging={dragId === item.id || undefined}
        data-drop-target={target || undefined}
        // dropping takes the target's slot, so a downward move lands below it and an upward one above
        data-drop-edge={target && dragId !== null ? (ids.indexOf(dragId) < index ? 'after' : 'before') : undefined}
        onDragStart={(event) => {
          setDragId(item.id)
          event.dataTransfer.effectAllowed = 'move'
          event.dataTransfer.setData('text/plain', item.id)
        }}
        onDragOver={(event) => {
          if (!dragId) return
          event.preventDefault()
          event.dataTransfer.dropEffect = 'move'
          setOverId(item.id)
        }}
        onDrop={(event) => {
          event.preventDefault()
          if (dragId) move(dragId, index)
          endDrag()
        }}
        onDragEnd={endDrag}
      >
        <SidebarNavItem
          to={pathOf(item.id)}
          active={selected === item.id}
          icon={projectIcon(item)}
          label={item.name}
          aria-label={item.private ? `${item.name}, private` : item.name}
          trailing={item.private ? <ProjectLock project={item} className="text-sidebar-nav" /> : undefined}
          className={withPulls.has(item.id) ? 'pr-14' : 'pr-8'}
          // the row is the drag source, not the link (a dragged link carries its URL and a text drag image)
          draggable={false}
          aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
          onClick={onNavigate}
          onKeyDown={(event) => {
            if (!event.altKey || (event.key !== 'ArrowUp' && event.key !== 'ArrowDown')) return
            event.preventDefault()
            move(item.id, event.key === 'ArrowUp' ? index - 1 : index + 1)
            // React moves the focused node while reordering; keep focus on it for the next press
            const link = event.currentTarget
            requestAnimationFrame(() => link.focus())
          }}
        />
        {withPulls.has(item.id) ? (
          <Tip label="Pull requests" side="right">
            <Link
              to={`/tasks/projects/${item.id}/pulls`}
              aria-label={`${item.name} pull requests`}
              draggable={false}
              className="absolute top-1/2 right-7 flex size-6 -translate-y-1/2 items-center justify-center rounded-md text-sidebar-nav opacity-0 transition-opacity outline-none group-hover/project:opacity-100 hover:bg-black/5 hover:text-sidebar-nav-active focus-visible:opacity-100 pointer-coarse:opacity-100 dark:hover:bg-white/8"
              onClick={onNavigate}
            >
              <ProviderMark provider="github" className="size-3.5" />
            </Link>
          </Tip>
        ) : null}
        <Tip label="Project settings" side="right">
          <Link
            to={`/tasks/projects/${item.id}/settings`}
            aria-label={`${item.name} settings`}
            draggable={false}
            className="absolute top-1/2 right-1 flex size-6 -translate-y-1/2 items-center justify-center rounded-md text-sidebar-nav opacity-0 transition-opacity outline-none group-hover/project:opacity-100 hover:bg-black/5 hover:text-sidebar-nav-active focus-visible:opacity-100 pointer-coarse:opacity-100 dark:hover:bg-white/8"
            onClick={onNavigate}
          >
            <Settings className="size-3.5" />
          </Link>
        </Tip>
      </div>
    )
  })
}

interface AreaNavProps {
  onNavigate?: () => void
  /** The phone drawer: shows the main menu without leaving the page. */
  onBack?: () => void
}

/** An area's name above its links. Inside another area (`parent`) and in the phone drawer it is also the way back. */
function AreaTitle({ label, parent, onNavigate, onBack }: AreaNavProps & { label: string; parent?: { to: string; label: string } }) {
  if (!onBack && !parent) return <h2 className="flex h-12 shrink-0 items-center px-2.5 text-[0.9375rem] font-semibold text-foreground"><span className="truncate">{label}</span></h2>
  const className = 'my-1.5 flex h-9 w-full min-w-0 shrink-0 items-center gap-2.5 rounded-md pr-2.5 pl-1 text-[0.8125rem] outline-none transition-colors duration-120 hover:bg-neutral-100 focus-visible:outline-1 focus-visible:outline-primary dark:hover:bg-white/6 flat:pl-2.5'
  const children = (
    <>
      {/* as wide as an icon tile (16px icon, padding and border), so the chevron lines up with the icons below */}
      <span className="flex h-4 w-[30px] shrink-0 items-center justify-center flat:w-[18px]">
        <ChevronDown className="size-3 rotate-90 text-primary dark:text-sidebar-nav" />
      </span>
      <span className="min-w-0 flex-1 truncate pr-6 text-center font-medium text-foreground">{label}</span>
    </>
  )
  return onBack
    ? <button type="button" aria-label="Back to the main menu" className={className} onClick={onBack}>{children}</button>
    : <Link to={parent!.to} aria-label={`Back to ${parent!.label}`} className={className} onClick={onNavigate}>{children}</Link>
}

/** A project's settings: Back to Tasks under the project's name, then the settings pages in their groups. */
function ProjectSettingsAreaNav({ onNavigate, onBack }: AreaNavProps) {
  const projectId = projectSettingsProjectOf(useLocation().pathname) ?? ''
  const workspace = useContext(WorkspaceContext)?.workspace
  const workspaceId = workspace?.id ?? ''
  const project = useProjects(workspaceId, workspaceId !== '').data?.find((item) => item.id === projectId)
  return (
    <>
      <AreaTitle label={project?.name ?? 'Project settings'} parent={{ to: `/tasks?project=${projectId}`, label: 'Tasks' }} onNavigate={onNavigate} onBack={onBack} />
      {projectSettingsGroups(workspace).map((group) => (
        <Fragment key={group.label}>
          <SidebarSection label={group.label} />
          {group.items.map((item) => (
            <SidebarNavItem key={item.section} to={projectSettingsPath(projectId, item.section)} icon={item.icon} label={item.label} onClick={onNavigate} />
          ))}
        </Fragment>
      ))}
    </>
  )
}

/** Admin → Limits: Back to Admin, then a page for each kind of limit. */
function AdminLimitsAreaNav({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <>
      {/* also in the drawer: Admin is the menu above this one */}
      <AreaTitle label="Limits" parent={{ to: '/admin', label: 'Admin' }} onNavigate={onNavigate} />
      {useAdminLimitsItems().map((item) => (
        <SidebarNavItem key={item.to} to={item.to} icon={item.icon} label={item.label} onClick={onNavigate} />
      ))}
    </>
  )
}

/** Inside Settings, Account settings or Admin, the area's links. */
function SettingsAreaNav({ area, onNavigate, onBack }: AreaNavProps & { area: SettingsAreaName }) {
  const { title } = useSettingsArea(area)
  return (
    <>
      <AreaTitle label={title} onBack={onBack} />
      <SettingsAreaLinks area={area} onNavigate={onNavigate} />
    </>
  )
}

/** A settings area's sections and links. `NoWorkspaceShell` shows them on their own. */
export function SettingsAreaLinks({ area, profileOnly, onNavigate }: { area: SettingsAreaName; profileOnly?: boolean; onNavigate?: () => void }) {
  const phone = useIsPhone()
  return useSettingsArea(area, profileOnly).sections.map((section) => (
    <Fragment key={section.label}>
      <SidebarSection label={section.label} />
      {section.items.map((item) => (
        <SidebarNavItem key={item.to} to={phone ? phonePath(item) : item.to} end={item.end} icon={item.icon} label={item.label} onClick={onNavigate} />
      ))}
    </Fragment>
  ))
}

function AreaNav({ area, ...props }: AreaNavProps & { area: SidebarArea }) {
  if (area === 'tasks') return <TasksAreaNav {...props} />
  if (area === 'project-settings') return <ProjectSettingsAreaNav {...props} />
  if (area === 'admin-limits') return <AdminLimitsAreaNav onNavigate={props.onNavigate} />
  return <SettingsAreaNav area={area} {...props} />
}

interface AppLinksProps {
  onNavigate?: () => void
  /** Unread count on the Chat item. */
  chatBadge?: number
  /** Unread Inbox threads on the Mail item. */
  mailBadge?: number
  /** Mail is on for the server; off, Mail does not show. */
  mailEnabled?: boolean
  /** Mail shows a "Beta" pill (Banyan Cloud). */
  mailBeta?: boolean
  /** Chat has an unread message, with or without a count. */
  chatUnread?: boolean
  /** Chat is a link instead of "Coming soon". Defaults to the build's setting. */
  chatEnabled?: boolean
  /** The root user (installation administrator) also gets the Admin link. */
  isRoot?: boolean
}

/** The products, the custom pages, Settings and Admin. A guest has Chat only (`GuestWorkspaceGate`). */
function AppLinks({ onNavigate, chatBadge, mailBadge, mailEnabled = false, mailBeta = false, chatUnread, chatEnabled: chat = chatEnabled, isRoot = false }: AppLinksProps) {
  const { pathname, search } = useLocation()
  const guest = useIsGuest()
  const project = new URLSearchParams(search).get('project')
  const links = WORKSPACE_LINKS.filter((link) => guest ? link.to === '/chat' : link.to !== '/mail' || mailEnabled)
  return (
    <>
      {links.map((link) => link.enabled || chat ? (
        <SidebarNavItem
          key={link.to}
          to={link.to === '/tasks' && project ? `/tasks?${new URLSearchParams({ project })}` : link.to}
          active={link.to === '/tasks' ? isTasksPath(pathname) : undefined}
          end={link.to === '/'}
          icon={link.icon}
          label={link.label}
          badge={link.to === '/chat' ? chatBadge : link.to === '/mail' ? mailBadge : undefined}
          unread={link.to === '/chat' ? chatUnread : undefined}
          trailing={link.to === '/mail' && mailBeta ? <BetaMark /> : undefined}
          onClick={onNavigate}
        />
      ) : (
        <SidebarNavComingSoon key={link.to} icon={link.icon} label={link.label} />
      ))}
      {guest ? null : (
        <>
          <CustomPageLinks onNavigate={onNavigate} />
          <SidebarSection label="Manage" />
          <SidebarNavItem to="/settings" icon={Settings} label="Settings" onClick={onNavigate} />
        </>
      )}
      {isRoot ? (
        <>
          {/* the installation, not the workspace: it sits apart at the bottom */}
          <div className="flex-1" aria-hidden="true" />
          <SidebarNavItem to="/admin" icon={SecurityUser} tone="neutral" label="Admin" onClick={onNavigate} />
          {demo ? null : <AdminAlertsItem onNavigate={onNavigate} />}
        </>
      ) : null}
    </>
  )
}

const openSearch = () => window.dispatchEvent(new CustomEvent('open-command-palette'))

/** The desktop rail: Search and the app links. It stays the same on every page. */
export function SidebarRail(props: AppLinksProps) {
  const guest = useIsGuest()
  return (
    <InRail value>
      <nav aria-label="Main" data-slot="sidebar-nav" data-rail className="group/sidebar-nav flex min-h-0 w-full flex-1 flex-col gap-0.5 overflow-hidden px-1.5 pb-2">
        {guest ? null : (
          <button type="button" data-slot="sidebar-nav-item" className={sidebarNavItemClass} onClick={openSearch}>
            <SidebarNavTile icon={Search} />
            <SidebarNavLabel>Search</SidebarNavLabel>
          </button>
        )}
        <AppLinks {...props} />
      </nav>
    </InRail>
  )
}

/** The desktop column beside the rail: the open page's own list (rendered into `pageListRef` by `InAppSidebar`), or the area's links. */
export function SidebarList({ area, pageListRef }: { area: SidebarArea | null; pageListRef: (element: HTMLDivElement | null) => void }) {
  const { pathname } = useLocation()
  return (
    <div data-slot="sidebar-nav" className="group/sidebar-nav flex min-h-0 flex-1 flex-col">
      {area ? (
        <div className="-mx-1 flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto overscroll-contain px-1 pb-2"><AreaNav area={area} /></div>
      ) : (
        <>
          <AreaTitle label={pageListTitle(pathname)} />
          <div ref={pageListRef} data-slot="sidebar-page-list" className="-mx-3 flex min-h-0 flex-1 flex-col" />
        </>
      )}
    </div>
  )
}

/** The phone drawer: the app links, or the open area's links with a way back to the app links. */
export function SidebarNav({ pageListRef, ...links }: AppLinksProps & {
  /** Set while the open page's own list (mail) shows here instead of the app links: the element it renders in. */
  pageListRef?: (element: HTMLDivElement | null) => void
}) {
  const { onNavigate } = links
  const { pathname } = useLocation()
  const guest = useIsGuest()
  const pageArea = sidebarAreaOf(pathname, guest)
  const pageList = pageListRef && hostsPageList(pathname) ? pageListTitle(pathname) : null
  // the area whose Back was pressed: the main menu shows until the page moves to another area
  const [mainMenuFor, setMainMenuFor] = useState<string | null>(null)
  const open = pageList ?? pageArea
  const content = open === mainMenuFor ? null : open
  // Only a change animates, so the first load and moves inside an area stay still.
  const [shown, setShown] = useState(content)
  const [enter, setEnter] = useState<'forward' | 'back' | null>(null)
  if (shown !== content) {
    setShown(content)
    setEnter(content === null ? 'back' : 'forward')
  }
  const onBack = () => setMainMenuFor(open)
  const paletteKeys = useBindings()['palette.open']

  return (
    <div data-slot="sidebar-nav" className="group/sidebar-nav flex min-h-0 flex-1 flex-col">
      {guest ? null : (
        <div className="px-1 pb-3">
          <button
            type="button"
            className="flex h-8 w-full min-w-0 items-center gap-2.5 rounded-md bg-neutral-100 pr-1.5 pl-2.5 text-[0.8125rem] font-medium text-muted-foreground transition-colors outline-none hover:bg-neutral-200 focus-visible:outline-1 focus-visible:outline-primary dark:bg-sidebar-tint/6 dark:inset-ring dark:inset-ring-sidebar-tint/10 dark:hover:bg-sidebar-tint/10"
            aria-label="Search"
            onClick={() => {
              onNavigate?.()
              openSearch()
            }}
          >
            <Search className="size-4 shrink-0 opacity-90" />
            <span className="min-w-0 flex-1 truncate text-left">Search</span>
            {paletteKeys ? (
              <Kbd className="h-auto rounded-md border border-neutral-300 bg-neutral-200 px-1.5 py-0.5 text-[0.6875rem] font-medium text-muted-foreground dark:border-sidebar-tint/18 dark:bg-white/6">{shortcutText(paletteKeys)}</Kbd>
            ) : null}
          </button>
        </div>
      )}
      {/* a new area slides in: forward from the right, back to the app links from the left */}
      <div
        key={content}
        data-slot="sidebar-nav-content"
        data-enter={enter ?? undefined}
        className="flex min-h-0 flex-1 flex-col data-enter:animate-in data-enter:fade-in data-enter:duration-200 data-[enter=back]:slide-in-from-left-6 data-[enter=forward]:slide-in-from-right-6 motion-reduce:animate-none"
      >
        {content && pageList ? (
          <>
            <AreaTitle label={pageList} onBack={onBack} />
            {/* the page renders its list here (`InAppSidebar`); it scrolls on its own */}
            <div ref={pageListRef} data-slot="sidebar-page-list" className="-mx-3 mt-2 flex min-h-0 flex-1 flex-col" />
          </>
        ) : (
          <div className="-mx-1 flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto overscroll-contain px-1 pb-2">
            {content && pageArea ? <AreaNav area={pageArea} onNavigate={onNavigate} onBack={onBack} /> : <AppLinks {...links} />}
          </div>
        )}
      </div>
    </div>
  )
}
