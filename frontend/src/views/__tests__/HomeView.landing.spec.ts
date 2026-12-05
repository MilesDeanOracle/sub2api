import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'

import HomeView from '../HomeView.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
        PlatformIcon: { template: '<span data-testid="platform-icon" />' },
      },
    },
  })
}

describe('HomeView landing mode', () => {
  beforeEach(() => {
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders the landing page instead of compact or legacy home modes', () => {
    const wrapper = mountHome()

    expect(wrapper.find('[data-testid="landing-home"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="protocol-panel"]').exists()).toBe(true)
  })

  it('switches API protocol examples when a tab is selected', async () => {
    const wrapper = mountHome()
    const initialPanel = wrapper.get('[data-testid="protocol-panel"]')

    expect(initialPanel.text()).toContain('/v1/chat/completions')

    const responsesTab = wrapper.get('[data-testid="protocol-tab-responses"]')
    await responsesTab.trigger('click')

    expect(responsesTab.attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="protocol-panel"]').text()).toContain('/v1/responses')
    expect(wrapper.get('[data-testid="protocol-panel"]').text()).toContain('"input": "Hello!"')
  })

  it('opens and closes the mobile navigation menu', async () => {
    const wrapper = mountHome()

    expect(wrapper.find('[data-testid="mobile-menu"]').exists()).toBe(false)

    await wrapper.get('[data-testid="mobile-menu-toggle"]').trigger('click')

    expect(wrapper.find('[data-testid="mobile-menu"]').exists()).toBe(true)

    await wrapper.get('[data-testid="mobile-menu-toggle"]').trigger('click')

    expect(wrapper.find('[data-testid="mobile-menu"]').exists()).toBe(false)
  })

  it('links the primary calls to action to login for anonymous visitors', () => {
    const wrapper = mountHome()
    const loginLinks = wrapper
      .findAllComponents(RouterLinkStub)
      .filter((link) => link.props('to') === '/login')

    expect(loginLinks.length).toBeGreaterThanOrEqual(3)
  })

  it('links the primary calls to action to the dashboard for authenticated users', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome()
    const dashboardLinks = wrapper
      .findAllComponents(RouterLinkStub)
      .filter((link) => link.props('to') === '/dashboard')

    expect(dashboardLinks.length).toBeGreaterThanOrEqual(2)
  })
})
