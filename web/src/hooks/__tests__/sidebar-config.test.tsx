import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router'
import { cleanup, render, renderHook, screen, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { parseSidebarModulesAdmin } from '@/features/system-settings/maintenance/config'
import { useAuthStore } from '@/stores/auth-store'

import { useSidebarConfig } from '../use-sidebar-config'
import { useSidebarData } from '../use-sidebar-data'
import { useSidebarView } from '../use-sidebar-view'

beforeEach(() => {
  vi.stubGlobal('localStorage', {
    getItem: () => null,
    setItem: () => undefined,
    removeItem: () => undefined,
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  useAuthStore.getState().auth.reset()
})

function sidebarFor(admin?: object, user?: object, canConfigure = true) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['status'], {
    SidebarModulesAdmin: admin ? JSON.stringify(admin) : '',
  })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'alice',
    role: 1,
    permissions: { sidebar_settings: canConfigure },
    sidebar_modules: user ? JSON.stringify(user) : '',
  })
  function Wrapper(props: { children: ReactNode }) {
    return (
      <QueryClientProvider client={client}>
        {props.children}
      </QueryClientProvider>
    )
  }
  const result = renderHook(
    () => useSidebarConfig(useSidebarData().navGroups),
    { wrapper: Wrapper }
  )
  return result
}

describe('security sidebar visibility', () => {
  it('old configurations show Profile after the subscription plans and keep API Keys', () => {
    const { result } = sidebarFor(
      { personal: { enabled: true, personal: true, topup: true } },
      { personal: { enabled: true, personal: true } }
    )
    expect(
      result.current
        .find((group) => group.id === 'general')
        ?.items.map((item) => item.title)
    ).toEqual([
      'Dashboard',
      'Model Square',
      'API Keys',
      'Usage Records',
      'Account Balance',
      'Referral Program',
      'Subscription Plans',
      'Profile',
    ])
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'API Keys')
    ).toBe(true)
  })
  it.each([
    [{ personal: { enabled: true, security: false } }, undefined],
    [{ personal: { enabled: false } }, { personal: { security: true } }],
    [undefined, { personal: { enabled: true, security: false } }],
    [undefined, { personal: { enabled: false } }],
  ])('admin or user disablement hides Profile (%j, %j)', (admin, user) => {
    const { result } = sidebarFor(admin, user)
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Profile')
    ).toBe(false)
  })
  it('users without sidebar configuration permission retain the admin view', () => {
    const { result } = sidebarFor(
      undefined,
      { personal: { security: false } },
      false
    )
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Profile')
    ).toBe(true)
  })
})

describe('console sidebar entries', () => {
  // The chat area, the playground and the task/drawing logs stay out of the
  // root menu. Their routes remain reachable by URL, and the admin-only
  // reporting workspaces (call analytics, audit) sit in the Admin group.
  const stillHidden = ['Chat', 'Playground', 'Task Logs']

  it('lists the console, personal and admin entries in order', () => {
    const { result } = sidebarFor()
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).toEqual([
      'Dashboard',
      'Model Square',
      'API Keys',
      'Usage Records',
      'Account Balance',
      'Referral Program',
      'Subscription Plans',
      'Profile',
      'Data Overview',
      'Model Call Analytics',
      'Audit Logs',
      'Channels',
      'Models',
      'Users',
      'Redemption Codes',
      'Subscriptions',
      'System Info',
      'Task Plugins',
      'System Settings',
    ])
    // The personal group was merged into the console group.
    expect(result.current.map((group) => group.title)).toEqual([
      'User Console',
      'Admin Console',
    ])
    for (const title of stillHidden) {
      expect(titles).not.toContain(title)
    }
  })

  it('keeps Profile in the console group', () => {
    const { result } = sidebarFor()
    const groupTitles = (id: string) =>
      result.current
        .find((group) => group.id === id)
        ?.items.map((item) => item.title)
    expect(groupTitles('general')).toContain('Profile')
    expect(groupTitles('admin')).not.toContain('Profile')
    expect(
      groupTitles('general')?.filter((title) => title === 'Profile')
    ).toHaveLength(1)
  })

  it('keeps the saved audit flag from duplicating the admin audit entry', () => {
    const config = parseSidebarModulesAdmin(
      '{"console":{"enabled":true,"log":true}}'
    )
    expect(config.console.audit).toBe(true)
    const { result } = sidebarFor(config)
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    // The audit workspace is an admin entry; the saved console.audit flag must
    // not add a second copy to the user console.
    expect(titles.filter((title) => title === 'Audit Logs')).toHaveLength(1)
    expect(
      result.current
        .find((group) => group.id === 'admin')
        ?.items.map((item) => item.title)
    ).toContain('Audit Logs')
    expect(titles).toContain('Usage Records')
  })

  it('hiding Usage Records leaves the rest of the menu', () => {
    const { result } = sidebarFor({ console: { enabled: true, log: false } })
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Usage Records')
    expect(titles).toContain('API Keys')
    expect(titles).toContain('Models')
  })
})

async function renderSidebarView(role: number) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['status'], { SidebarModulesAdmin: '' })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'alice',
    role,
  })
  function SidebarViewProbe() {
    const { navGroups } = useSidebarView()
    return (
      <div>
        {navGroups.map((group) => (
          <section key={group.id} data-testid={`group-${group.id}`}>
            <h2>{group.title}</h2>
            <ul>
              {group.items.map((item) => (
                <li key={item.title}>{item.title}</li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    )
  }
  const root = createRootRoute()
  const index = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: SidebarViewProbe,
  })
  const router = createRouter({
    routeTree: root.addChildren([index]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('sidebar view by role', () => {
  it('admin sees only the admin console and not the user console menu', async () => {
    await renderSidebarView(10)
    const adminGroup = await screen.findByTestId('group-admin')
    expect(screen.queryByTestId('group-general')).not.toBeInTheDocument()
    expect(adminGroup).toHaveTextContent('Channels')
    expect(screen.queryByText('Dashboard')).not.toBeInTheDocument()
    expect(screen.queryByText('API Keys')).not.toBeInTheDocument()
    expect(screen.queryByText('Profile')).not.toBeInTheDocument()
  })

  it('super admin sees data overview inside the admin console only', async () => {
    await renderSidebarView(100)
    const adminGroup = await screen.findByTestId('group-admin')
    expect(screen.queryByTestId('group-general')).not.toBeInTheDocument()
    expect(within(adminGroup).getByText('Data Overview')).toBeInTheDocument()
    expect(within(adminGroup).getByText('System Settings')).toBeInTheDocument()
  })

  it('regular user still sees the user console and not the admin console', async () => {
    await renderSidebarView(1)
    const generalGroup = await screen.findByTestId('group-general')
    expect(generalGroup).toHaveTextContent('Dashboard')
    expect(generalGroup).toHaveTextContent('API Keys')
    expect(screen.queryByTestId('group-admin')).not.toBeInTheDocument()
  })
})
