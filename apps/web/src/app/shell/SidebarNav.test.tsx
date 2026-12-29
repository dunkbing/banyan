import { expect, test } from 'bun:test'
import { fireEvent, render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, MemoryRouter, useLocation } from 'react-router'
import { InAppSidebar } from './InAppSidebar'
import { sidebarAreaOf, SidebarSlotContext } from './sidebarSlot'
import { SidebarList, SidebarNav, SidebarRail } from './SidebarNav'

function Location() {
  const location = useLocation()
  return <output data-testid="location">{location.pathname}{location.search}</output>
}

test('the task navigation includes a current calendar week view', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/tasks']}>
        <SidebarNav />
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )

  fireEvent.click(view.getByRole('link', { name: 'This week' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?view=current_week')
  expect(view.getByRole('link', { name: 'This week' }).dataset.active).toBe('true')
  fireEvent.click(view.getByRole('link', { name: 'My week' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?view=my_week')
  expect(view.getByRole('link', { name: 'My week' }).dataset.active).toBe('true')
})

test('task views keep the selected project', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/tasks?project=project-r']}>
        <SidebarNav />
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )

  fireEvent.click(view.getByRole('link', { name: 'My tasks' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?project=project-r&view=mine')

  fireEvent.click(view.getByRole('link', { name: 'This week' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?project=project-r&view=current_week')

  fireEvent.click(view.getByRole('link', { name: 'My week' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?project=project-r&view=my_week')

  fireEvent.click(view.getByRole('link', { name: 'All tasks' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?project=project-r')
})

test('settings pages are not duplicated in the main sidebar', () => {
  const view = render(
    <MemoryRouter>
      <SidebarNav />
    </MemoryRouter>,
  )

  expect(view.getByRole('link', { name: 'Settings' })).toBeTruthy()
  expect(view.queryByRole('link', { name: 'Members' })).toBeNull()
  expect(view.queryByRole('link', { name: 'Sessions' })).toBeNull()
})

test('docs are enabled in the sidebar and highlight on page routes', () => {
  const view = render(
    <MemoryRouter initialEntries={['/']}>
      <SidebarNav mailEnabled />
      <Location />
    </MemoryRouter>,
  )

  const docs = view.getByRole('link', { name: 'Docs' })
  expect(docs.textContent).not.toContain('Coming soon')
  fireEvent.click(docs)
  expect(view.getByTestId('location').textContent).toBe('/docs')
  expect(view.getByRole('link', { name: 'Docs' }).dataset.active).toBe('true')
  // Mail and Chat are products.
  const mail = view.getByRole('link', { name: 'Mail' })
  fireEvent.click(mail)
  expect(view.getByTestId('location').textContent).toBe('/mail')
  expect(view.getByRole('link', { name: 'Chat' })).toBeTruthy()
})

test('Mail is not in the sidebar while Mail is off for the server', () => {
  const view = render(<MemoryRouter initialEntries={['/']}><SidebarNav /></MemoryRouter>)
  expect(view.queryByText('Mail')).toBeNull()
  expect(view.getByRole('link', { name: 'Agents' })).toBeTruthy()
})

test('chat and direct messages are not products in production: Chat is "Coming soon"', () => {
  const view = render(
    <MemoryRouter initialEntries={['/']}>
      <SidebarNav chatEnabled={false} chatBadge={4} />
    </MemoryRouter>,
  )

  expect(view.queryAllByRole('link', { name: /Chat/ })).toHaveLength(0)
  expect((view.getByRole('button', { name: /Chat/ }) as HTMLButtonElement).disabled).toBe(true)
  expect(view.getByRole('button', { name: /Chat/ }).textContent).toContain('Coming soon')
  expect(view.queryAllByText('Direct messages')).toHaveLength(0)
})

test('in a development build Chat is a link that highlights on its routes', () => {
  const view = render(
    <MemoryRouter initialEntries={['/']}>
      <SidebarNav chatEnabled />
      <Location />
    </MemoryRouter>,
  )

  fireEvent.click(view.getByRole('link', { name: 'Chat' }))
  expect(view.getByTestId('location').textContent).toBe('/chat')
  expect(view.getByRole('link', { name: 'Chat' }).dataset.active).toBe('true')
  expect(view.getByRole('link', { name: 'Chat' }).querySelectorAll('[data-slot=sidebar-nav-badge]')).toHaveLength(0)
})

test('the chat count shows on the Chat item, is in its name, stops at 99+ and hides at zero', () => {
  const badgeOf = (count: number | undefined) => {
    const view = render(
      <MemoryRouter initialEntries={['/']}>
        <SidebarNav chatEnabled chatBadge={count} />
      </MemoryRouter>,
    )
    const link = view.getByRole('link', { name: /^Chat/ })
    const result = { name: link.getAttribute('aria-label'), badge: link.querySelector('[data-slot=sidebar-nav-badge]')?.textContent ?? null }
    view.unmount()
    return result
  }

  expect(badgeOf(3)).toEqual({ name: 'Chat, 3 unread', badge: '3' })
  expect(badgeOf(120)).toEqual({ name: 'Chat, 120 unread', badge: '99+' })
  expect(badgeOf(0)).toEqual({ name: 'Chat', badge: null })
  expect(badgeOf(undefined)).toEqual({ name: 'Chat', badge: null })
})

/** The desktop shell in small: the rail, the column beside it, and a page that renders its own list. */
function DesktopShell() {
  const [slot, setSlot] = useState<HTMLElement | null>(null)
  const { pathname } = useLocation()
  return (
    <SidebarSlotContext value={slot}>
      <div data-testid="rail"><SidebarRail chatEnabled /></div>
      <aside data-testid="list"><SidebarList area={sidebarAreaOf(pathname, false)} pageListRef={setSlot} /></aside>
      <main data-testid="page">
        <InAppSidebar>
          <nav aria-label="Pages">page tree</nav>
        </InAppSidebar>
      </main>
      <Link to="/docs/page-1">Open docs</Link>
      <Link to="/tasks/projects/p1/settings">Open project settings</Link>
      <Location />
    </SidebarSlotContext>
  )
}

test('on desktop the rail stays the same on every page while the column beside it changes', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/tasks?view=mine']}>
        <DesktopShell />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  const rail = view.getByTestId('rail')
  const list = view.getByTestId('list')
  const links = () => [...rail.querySelectorAll('a')].map((link) => link.textContent)
  const active = () => [...rail.querySelectorAll('[data-active=true]')].map((link) => link.textContent)
  const all = links()
  expect(all).toEqual(['Home', 'Chat', 'Agents', 'Tasks', 'Docs', 'Settings'])
  expect(active()).toEqual(['Tasks'])
  expect(list.textContent).toContain('My tasks')

  fireEvent.click(view.getByText('Open docs'))
  expect(links()).toEqual(all)
  expect(active()).toEqual(['Docs'])
  expect(list.contains(view.getByRole('navigation', { name: 'Pages' }))).toBe(true)
  expect(view.getByTestId('page').textContent).toBe('')

  fireEvent.click(view.getByRole('link', { name: 'Settings' }))
  expect(links()).toEqual(all)
  expect(list.textContent).toContain('Members')
  expect(view.queryByRole('button', { name: 'Back to the main menu' })).toBeNull()
})

test('project settings lead back to the tasks of the project', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/']}><DesktopShell /></MemoryRouter>
    </QueryClientProvider>,
  )
  fireEvent.click(view.getByText('Open project settings'))
  fireEvent.click(view.getByRole('link', { name: 'Back to Tasks' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks?project=p1')
})

test('in the mobile drawer Back shows the main menu and stays on the page', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/tasks', '/profile/appearance']} initialIndex={1}>
        <SidebarNav />
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  fireEvent.click(view.getByRole('button', { name: 'Back to the main menu' }))
  expect(view.getByTestId('location').textContent).toBe('/profile/appearance')
  expect(view.getByRole('link', { name: 'Tasks' })).toBeTruthy()
  expect(view.queryByRole('link', { name: 'Appearance' })).toBeNull()
})

test('Tasks has its own area: views, task pages and projects leave the main menu', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/']}>
        <SidebarNav />
        <Link to="/tasks?view=overdue">Open overdue</Link>
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  expect(view.queryByRole('link', { name: 'Task views' })).toBeNull()
  expect(view.queryByRole('link', { name: 'My tasks' })).toBeNull()

  fireEvent.click(view.getByText('Open overdue'))
  expect(view.getByRole('button', { name: 'Back to the main menu' }).textContent).toBe('Tasks')
  expect(view.getByRole('link', { name: 'Overdue' }).dataset.active).toBe('true')
  fireEvent.click(view.getByRole('link', { name: 'Task views' }))
  expect(view.getByTestId('location').textContent).toBe('/views')
  expect(view.getByRole('button', { name: 'Back to the main menu' }).textContent).toBe('Tasks')
})

test('the task trash sits in the Tasks area, which stays open while the trash is shown', () => {
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/tasks']}>
        <SidebarNav />
        <Location />
      </MemoryRouter>
    </QueryClientProvider>,
  )

  fireEvent.click(view.getByRole('link', { name: 'Task trash' }))
  expect(view.getByTestId('location').textContent).toBe('/tasks-trash')
  expect(view.getByRole('button', { name: 'Back to the main menu' }).textContent).toBe('Tasks')
  expect(view.getByRole('link', { name: 'Task trash' }).dataset.active).toBe('true')
})
