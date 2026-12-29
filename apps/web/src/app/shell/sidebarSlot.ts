import { createContext, useContext } from 'react'
import { isAdminLimitsPath, settingsAreaOf, type SettingsAreaName } from '@/features/settings/settingsNav'
import { projectSettingsProjectOf } from '@/features/tasks/projectSettingsNav'

/** The place in the app sidebar for a page's own list. */
export const SidebarSlotContext = createContext<HTMLElement | null>(null)

/** Pages with their own list (the page tree, the conversations, the mail folders): on desktop it moves into the app sidebar. */
export function hostsPageList(pathname: string): boolean {
  return /^\/(docs|chat|mail)(\/|$)/.test(pathname)
}

/** On a phone, docs and chat show their list as the page itself; the mail folders have no room there, so the drawer holds them. */
export function drawerHostsPageList(pathname: string): boolean {
  return /^\/mail(\/|$)/.test(pathname)
}

/** The page's list shows in the app sidebar, not beside it. */
export function useInAppSidebar(): boolean {
  return useContext(SidebarSlotContext) !== null
}

/** Tasks, its saved views and its trash. */
export const isTasksPath = (pathname: string) => /^\/(tasks|tasks-trash|tasks-import|views)(\/|$)/.test(pathname)

export type SidebarArea = SettingsAreaName | 'tasks' | 'project-settings' | 'admin-limits'

/** The area with its own sidebar links that a page belongs to. A guest has only the account settings. */
export function sidebarAreaOf(pathname: string, guest: boolean): SidebarArea | null {
  if (isAdminLimitsPath(pathname)) return 'admin-limits'
  const settings = settingsAreaOf(pathname)
  if (settings || guest) return settings
  if (projectSettingsProjectOf(pathname)) return 'project-settings'
  return isTasksPath(pathname) ? 'tasks' : null
}
