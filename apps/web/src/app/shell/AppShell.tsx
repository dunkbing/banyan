import { ShortcutProvider } from '@/shortcuts/ShortcutProvider'
import { useShortcutBindings } from '@/shortcuts/useShortcutBindings'
import { SequenceHint } from '@/shortcuts/SequenceHint'
import { ShortcutHelpDialog } from '@/shortcuts/ShortcutHelpDialog'
import { NavigationCommands, useGlobalCommands } from './globalCommands'
import { NewTaskProvider } from '@/features/tasks/newTask'
import { useCommand } from '@/shortcuts/useCommand'
import { useContext, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { whenIdle } from '@/lib/whenIdle'
import { useWorkspaceEvents } from '@/features/realtime/useWorkspaceEvents'
import { ChatProvider } from '@/features/chat/api/ChatProvider'
import { emitMailEvent, resyncMail } from '@/features/mail/api/events'
import { useMailInboxUnread } from '@/features/mail/api/queries'
import { useMailEnabled } from '@/features/mail/enabled'
import { ComposerDock, ComposerDockError } from '@/features/mail/compose/ComposerDock'
import { useChatBadges } from '@/features/chat/api/queries'
import { useHasUnreadNotifications } from '@/features/inbox/api'
import { startPushWorker } from '@/features/realtime/push'
import { preloadPageEditorWhenIdle } from '@/features/docs/editor/loadPageEditor'
import { useUnreadFavicon } from '@/lib/favicon'
import { chatEnabled } from './productNavigation'
import { Outlet, useLocation } from 'react-router'
import { SidebarLeft as PanelLeft } from 'reicon-react'
import { decideStartPage } from '@/features/home/startPage'
import { cn } from 'cn'
import { SideSheet, SideSheetContent } from '@/components/common/SideSheet'
import { ErrorBoundary } from '@/components/common/ErrorBoundary'
import { Tip } from '@/components/common/Tip'
import { useWorkspace, WorkspaceContext } from '@/features/workspaces/workspaceContext'
import { useIsGuest, useIsInstallationAdmin } from '@/features/workspaces/permissions'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'
import { ActivityBell } from './ActivityBell'
import { CommandPalette } from './CommandPalette'
import { ConnectionBanner } from './ConnectionBanner'
import { MailServerBanner } from './MailServerBanner'
import { ReadOnlyBanner } from './ReadOnlyBanner'
import { SidebarList, SidebarNav, SidebarRail } from './SidebarNav'
import { Topbar } from './Topbar'
import { UserMenu } from './UserMenu'
import { SidebarResizeHandle, useSidebarWidth } from './pageListWidth'
import { MobileDock } from './MobileDock'
import { preloadPages } from './preloadPages'
import { ProfilePopoverProvider } from './ProfilePopover'
import { NoWorkspaceShell } from './NoWorkspaceShell'
import { setOpenPage, useAppSidebarTheme } from '@/lib/customTheme'
import { MenuSurfaceContext } from '@/components/ui/menuSurface'
import { useSidebarMenuSurface } from './sidebarMenu'
import { drawerHostsPageList, hostsPageList, sidebarAreaOf, SidebarSlotContext } from './sidebarSlot'
import { PullOverlay } from '@/features/pulls/PullOverlay'
import { useBillingEnabled } from '@/features/workspaces/billing'

const RAIL_WIDTH = 76

const desktopQuery = '(min-width: 900px)'
const subscribeDesktop = (onChange: () => void) => {
  const media = window.matchMedia(desktopQuery)
  media.addEventListener('change', onChange)
  return () => media.removeEventListener('change', onChange)
}
const isDesktop = () => window.matchMedia(desktopQuery).matches

/** The signed-in app. With no workspace, `WorkspaceProvider` lets in only Admin (operators) and account settings. */
export function AppShell() {
  return useContext(WorkspaceContext) ? <WorkspaceShell /> : <NoWorkspaceShell />
}

/** Shortcuts exist only here, with the user's own keys; the sign-in pages have none. */
function WorkspaceShell() {
  const { overrides } = useShortcutBindings()
  return (
    <ShortcutProvider overrides={overrides}>
      {/* mail shares the live socket: app/ wires its handlers, so chat does not import mail */}
      <ChatProvider enabled={chatEnabled} onMailEvent={emitMailEvent} onResync={resyncMail}>
        <Shell />
      </ChatProvider>
    </ShortcutProvider>
  )
}

function Shell() {
  const { workspace } = useWorkspace()
  const guest = useIsGuest()
  const live = useWorkspaceEvents(workspace.id)
  const { total: chatBadge, unread: chatUnread } = useChatBadges()
  const mailEnabled = useMailEnabled()
  // Banyan Cloud: Mail is still in beta there
  const mailBeta = useBillingEnabled()
  const mailBadge = useMailInboxUnread()
  // The tab icon gets a dot while chat, mail or the Inbox has something unread. A guest has only chat.
  const inboxUnread = useHasUnreadNotifications(workspace.id, !guest).data === true
  const isRoot = useIsInstallationAdmin()
  useUnreadFavicon(chatBadge + mailBadge + (inboxUnread ? 1 : 0))
  // Signed in: the worker that shows notifications may run. This asks for no permission.
  useEffect(() => startPushWorker(), [])
  // The rich text editor (tasks, comments, docs, the new task dialog) is ready before its first use. A guest
  // never opens them.
  useEffect(() => (guest ? undefined : preloadPageEditorWhenIdle()), [guest])
  const queryClient = useQueryClient()
  useEffect(() => (guest ? undefined : whenIdle(() => preloadPages(queryClient, workspace.id))), [guest, queryClient, workspace.id])
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  // One saved preference for every area with links; a page's own list always shows
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => window.localStorage.getItem('banyan:sidebar_collapsed') === 'true')
  const toggleSidebar = () => setSidebarCollapsed((collapsed) => !collapsed)
  const desktop = useSyncExternalStore(subscribeDesktop, isDesktop)
  const { pathname, search } = useLocation()
  // Banyan opened on another page than Home: it stays there, and Home no longer sends it to the start page
  useEffect(() => {
    if (pathname !== '/') decideStartPage()
  }, [pathname])
  // Any move to another page closes the mobile drawer: sidebar links, the account menu (Appearance…), Back and the rest
  const [drawerPage, setDrawerPage] = useState(pathname + search)
  if (drawerPage !== pathname + search) {
    setDrawerPage(pathname + search)
    setDrawerOpen(false)
  }
  // Beside the rail: the page's own list (docs, chat) or the area's links (Tasks, Settings). Home and Agents have neither.
  const hostsList = desktop && hostsPageList(pathname)
  const area = sidebarAreaOf(pathname, guest)
  const listOpen = hostsList || (area !== null && !sidebarCollapsed)
  const [listWidth, setListWidth] = useSidebarWidth()
  const [resizing, setResizing] = useState(false)
  const [pageListSlot, setPageListSlot] = useState<HTMLElement | null>(null)
  // on a phone the drawer holds the mail folders; the slot exists only while the drawer is open
  const drawerHostsList = !desktop && drawerHostsPageList(pathname)
  const [drawerListSlot, setDrawerListSlot] = useState<HTMLElement | null>(null)
  // Account settings → Appearance → Custom colours the sidebar too, not only chat
  const sidebarTheme = useAppSidebarTheme()
  // Appearance → Per app colours docs, chat, tasks and mail each in their own way; before paint, so no page shows wrong colours
  useLayoutEffect(() => {
    setOpenPage(pathname)
    return () => setOpenPage(null)
  }, [pathname])
  // A move to another part of the app fades in; moves inside one (a channel, a doc, a settings page) stay still.
  const content = useRef<HTMLDivElement>(null)
  const section = pathname.split('/')[1]
  const shownSection = useRef(section)
  useLayoutEffect(() => {
    if (shownSection.current === section) return
    shownSection.current = section
    if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) content.current?.animate?.({ opacity: [0, 1] }, { duration: 140, easing: 'ease-out' })
  }, [section])
  // the sidebar menus share one look and the custom theme
  const menuSurface = useSidebarMenuSurface()

  useLayoutEffect(() => {
    const viewport = window.visualViewport
    const resetDocumentScroll = () => {
      // The shell scrolls inside panes. Safari can also pan the outer document
      // when any input opens the keyboard, even after the shell has mounted.
      // Leave panning alone while the user is pinch-zoomed.
      if (viewport && viewport.scale > 1) return
      if (window.scrollX || window.scrollY || document.body.scrollTop || viewport?.offsetTop) {
        window.scrollTo({ top: 0, left: 0, behavior: 'instant' })
        document.body.scrollTop = 0
      }
    }
    resetDocumentScroll()
    window.addEventListener('scroll', resetDocumentScroll)
    viewport?.addEventListener('resize', resetDocumentScroll)
    viewport?.addEventListener('scroll', resetDocumentScroll)
    return () => {
      window.removeEventListener('scroll', resetDocumentScroll)
      viewport?.removeEventListener('resize', resetDocumentScroll)
      viewport?.removeEventListener('scroll', resetDocumentScroll)
    }
  }, [])

  useCommand('palette.open', () => setPaletteOpen((open) => !open))
  const [helpOpen, setHelpOpen] = useState(false)
  useGlobalCommands({ openPalette: () => setPaletteOpen(true), openHelp: () => setHelpOpen(true) })

  useEffect(() => {
    const onOpen = () => setPaletteOpen(true)
    window.addEventListener('open-command-palette', onOpen)
    return () => window.removeEventListener('open-command-palette', onOpen)
  }, [])

  useEffect(() => {
    window.localStorage.setItem('banyan:sidebar_collapsed', String(sidebarCollapsed))
  }, [sidebarCollapsed])

  return (
    <ProfilePopoverProvider>
    <NewTaskProvider>
    <SidebarSlotContext value={hostsList ? pageListSlot : drawerHostsList ? drawerListSlot : null}>
    {/* Floating navigation (Account settings → Appearance, desktop): framed panels on a dotted backdrop */}
    <div className="flex h-[var(--app-height,100svh)] w-full overflow-hidden bg-background pt-[env(safe-area-inset-top,0px)] pl-[env(safe-area-inset-left,0px)] pr-[env(safe-area-inset-right,0px)] min-[900px]:floating:gap-2 min-[900px]:floating:p-2">
      <aside
        className={cn(
          sidebarTheme.scheme,
          'relative flex shrink-0 overflow-hidden border-r border-sidebar-edge bg-sidebar bg-linear-to-b from-sidebar-wash to-transparent to-[520px] text-sidebar-foreground max-[899px]:hidden floating:rounded-lg floating:border',
          resizing && 'select-none',
        )}
        style={{ ...sidebarTheme.style, width: listOpen ? RAIL_WIDTH + listWidth : RAIL_WIDTH }}
      >
        <MenuSurfaceContext value={menuSurface}>
          <div className="flex shrink-0 flex-col items-center bg-black/4 dark:bg-black/20" style={{ width: RAIL_WIDTH }}>
            <div className="flex shrink-0 flex-col items-center gap-1 pt-2 pb-1">
              <WorkspaceSwitcher />
              {/* a guest has no Activity page */}
              {guest ? null : <ActivityBell unread={inboxUnread} />}
            </div>
            <SidebarRail chatBadge={chatBadge} chatUnread={chatUnread} mailBadge={mailBadge} mailEnabled={mailEnabled} mailBeta={mailBeta} isRoot={isRoot} />
            <div className="flex shrink-0 flex-col items-center gap-1 py-2">
              {/* only an area's links can be hidden; elsewhere the button keeps its place, so the rail never moves */}
              <Tip label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'} side="right">
                <button
                  type="button"
                  className={cn('flex size-8 shrink-0 items-center justify-center rounded-md text-sidebar-nav transition-colors outline-none hover:bg-black/4 hover:text-sidebar-nav-active focus-visible:outline-1 focus-visible:outline-primary dark:hover:bg-white/5', !area && 'invisible')}
                  aria-label={sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                  onClick={toggleSidebar}
                >
                  <PanelLeft className={cn('size-[18px] opacity-90', sidebarCollapsed && 'rotate-180')} />
                </button>
              </Tip>
              <UserMenu collapsed />
            </div>
          </div>
          {listOpen ? (
            <div className="relative flex shrink-0 flex-col border-l border-sidebar-edge px-3" style={{ width: listWidth }}>
              <SidebarList area={area} pageListRef={setPageListSlot} />
              <SidebarResizeHandle width={listWidth} onResize={setListWidth} onDragging={setResizing} />
            </div>
          ) : null}
        </MenuSurfaceContext>
      </aside>

      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col bg-background min-[900px]:floating:overflow-hidden min-[900px]:floating:rounded-lg min-[900px]:floating:border">
        <ConnectionBanner live={live} />
        <MailServerBanner />
        <ReadOnlyBanner />
        <Topbar onOpenDrawer={() => setDrawerOpen(true)} inboxUnread={inboxUnread} />
        <div ref={content} className="flex min-h-0 min-w-0 flex-1 flex-col">
          <ErrorBoundary resetKey={pathname}>
            <Outlet />
          </ErrorBoundary>
        </div>
        <MobileDock chatBadge={chatBadge} chatUnread={chatUnread} mailBadge={mailBadge} mailEnabled={mailEnabled} />
      </div>

      <SideSheet open={drawerOpen} onOpenChange={setDrawerOpen}>
        <SideSheetContent
          side="right"
          aria-label="Navigation"
          className={cn(sidebarTheme.scheme, 'z-[41] w-[min(280px,84vw)] overflow-hidden rounded-l-2xl border-l border-sidebar-edge bg-sidebar bg-linear-to-b from-sidebar-wash to-transparent to-[520px] px-3 pt-[calc(12px+env(safe-area-inset-top,0px))] pb-[calc(12px+env(safe-area-inset-bottom,0px))] text-sidebar-foreground')}
          style={sidebarTheme.style}
        >
          <MenuSurfaceContext value={menuSurface}>
            <SidebarNav onNavigate={() => setDrawerOpen(false)} pageListRef={drawerHostsList ? setDrawerListSlot : undefined} chatBadge={chatBadge} chatUnread={chatUnread} mailBadge={mailBadge} mailEnabled={mailEnabled} mailBeta={mailBeta} isRoot={isRoot} />
          </MenuSurfaceContext>
        </SideSheetContent>
      </SideSheet>

      {/* a guest has nothing the palette searches (tasks, docs) */}
      {paletteOpen && !guest ? <CommandPalette key={workspace.id} onClose={() => setPaletteOpen(false)} /> : null}
      {helpOpen ? <ShortcutHelpDialog onClose={() => setHelpOpen(false)} mailEnabled={mailEnabled} /> : null}
      <NavigationCommands />
      {/* a pull request opens over any page (`?pr=owner/repo/n`) */}
      {!guest ? <PullOverlay /> : null}
      <SequenceHint />
      {/* the floating mail composers stay open on every page (Mail on; a guest has no mailbox) */}
      {mailEnabled && !guest ? (
        <ErrorBoundary resetKey={workspace.id} fallback={<ComposerDockError />}>
          <ComposerDock key={workspace.id} />
        </ErrorBoundary>
      ) : null}
    </div>
    </SidebarSlotContext>
    </NewTaskProvider>
    </ProfilePopoverProvider>
  )
}
