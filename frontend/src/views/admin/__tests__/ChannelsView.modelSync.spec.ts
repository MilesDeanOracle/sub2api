import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  BUILTIN_PLATFORM_CATALOG,
  resetPlatformCatalog,
  setPlatformCatalog
} from '@/constants/platformCatalog'
import ChannelsView from '@/views/admin/ChannelsView.vue'

const { listChannels, getGroups, syncPricingModels, syncGroupModels, showSuccess, showError, showInfo } = vi.hoisted(() => ({
  listChannels: vi.fn(),
  getGroups: vi.fn(),
  syncPricingModels: vi.fn(),
  syncGroupModels: vi.fn(),
  showInfo: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    channels: { list: listChannels, syncPricingModels, syncGroupModels },
    groups: { getAll: getGroups },
    settings: { getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false }) }
  }
}))

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError, showInfo }) }))

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))

function mountView() {
  return mount(ChannelsView, {
    global: {
      stubs: {
        AppLayout: defineComponent({ template: '<main><slot /></main>' }),
        TablePageLayout: defineComponent({
          template: '<section><slot name="filters" /><slot name="table" /><slot name="pagination" /></section>'
        }),
        BaseDialog: defineComponent({
          props: ['show'],
          template: '<section v-if="show"><slot /><slot name="footer" /></section>'
        }),
        PricingEntryCard: defineComponent({
          props: ['entry'],
          template: '<div class="pricing-entry">{{ entry.models.join(", ") }}</div>'
        }),
        DataTable: true,
        Pagination: true,
        ConfirmDialog: true,
        EmptyState: true,
        Select: true,
        Icon: true,
        PlatformIcon: true,
        Toggle: true
      }
    }
  })
}

async function openDialog(wrapper: ReturnType<typeof mountView>) {
  await flushPromises()
  await wrapper.findAll('button').find(button => button.text() === 'admin.channels.createChannel')!.trigger('click')
  await flushPromises()
}

async function enablePlatform(wrapper: ReturnType<typeof mountView>, platform: string) {
  const label = wrapper.findAll('label').find(label => label.text() === `admin.groups.platforms.${platform}`)
  expect(label).toBeDefined()
  await label!.get('input[type="checkbox"]').setValue(true)
  await wrapper.findAll('button.channel-tab').find(button => button.text() === `admin.groups.platforms.${platform}`)!.trigger('click')
}

function visibleSyncButtons(wrapper: ReturnType<typeof mountView>) {
  return wrapper.findAll('button').filter(button => button.isVisible() && [
    'admin.channels.form.syncLatestModels',
    'admin.channels.form.syncingModels'
  ].includes(button.text()))
}

function groupSyncButton(wrapper: ReturnType<typeof mountView>) {
  return wrapper.findAll('button').find(button => button.isVisible() && button.text() === 'admin.channels.form.syncGroupModels')!
}

function groupCheckbox(wrapper: ReturnType<typeof mountView>, name: string) {
  return wrapper.findAll('label').find(label => label.isVisible() && label.text().includes(name))!.get('input[type="checkbox"]')
}

describe('ChannelsView pricing model sync', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    listChannels.mockResolvedValue({ items: [], total: 0 })
    getGroups.mockResolvedValue([])
    syncPricingModels.mockReset()
    syncGroupModels.mockReset()
  })

  afterEach(() => {
    resetPlatformCatalog()
  })

  it('syncs only checked groups and preserves existing models and wildcard pricing', async () => {
    getGroups.mockResolvedValue([
      { id: 1, name: 'Primary pool', platform: 'openai' },
      { id: 2, name: 'Secondary pool', platform: 'composite' },
      { id: 3, name: 'Unselected pool', platform: 'openai' }
    ])
    syncPricingModels.mockResolvedValue({ models: ['gpt-4*', 'custom'] })
    syncGroupModels.mockResolvedValue({ models: ['GPT-4o', ' Custom ', 'gpt-5', 'GPT-5', 'alias', ''] })
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, 'openai')
    expect(groupSyncButton(wrapper).attributes('disabled')).toBeDefined()
    await groupCheckbox(wrapper, 'Primary pool').setValue(true)
    await groupCheckbox(wrapper, 'Secondary pool').setValue(true)
    await visibleSyncButtons(wrapper)[0].trigger('click')
    await flushPromises()
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(syncGroupModels).toHaveBeenCalledWith('openai', [1, 2])
    expect(wrapper.findAll('.pricing-entry').map(entry => entry.text())).toEqual(['gpt-4*, custom', 'gpt-5, alias'])
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.pricing-entry')).toHaveLength(2)
    expect(showSuccess).toHaveBeenLastCalledWith('admin.channels.form.syncModelsAlreadyUpToDate')
    wrapper.unmount()
  })

  it('works without a pricing catalog and splits large lists into saveable entries', async () => {
    getGroups.mockResolvedValue([{ id: 8, name: 'Test pool', platform: 'cline' }])
    syncGroupModels.mockResolvedValue({ models: Array.from({ length: 101 }, (_, i) => `model-${i}`) })
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, 'cline')
    await groupCheckbox(wrapper, 'Test pool').setValue(true)
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(syncGroupModels).toHaveBeenCalledWith('cline', [8])
    expect(wrapper.findAll('.pricing-entry').map(entry => entry.text().split(', ').length)).toEqual([100, 1])
    wrapper.unmount()
  })

  it('distinguishes empty and failed queries, and ignores stale results after closing', async () => {
    getGroups.mockResolvedValue([{ id: 5, name: 'Test pool', platform: 'openai' }])
    let resolveSync!: (result: { models: string[] }) => void
    syncGroupModels.mockResolvedValueOnce({ models: [] }).mockResolvedValueOnce(null).mockRejectedValueOnce(new Error('offline'))
      .mockReturnValueOnce(new Promise(resolve => { resolveSync = resolve }))
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, 'openai')
    await groupCheckbox(wrapper, 'Test pool').setValue(true)
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(showInfo).toHaveBeenCalledWith('admin.channels.form.noGroupModels')
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('admin.channels.form.groupSyncNeedsUpgrade')
    await groupSyncButton(wrapper).trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.pricing-entry').exists()).toBe(false)
    await groupSyncButton(wrapper).trigger('click')
    expect(groupCheckbox(wrapper, 'Test pool').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[form="channel-form"]').attributes('disabled')).toBeDefined()
    await wrapper.findAll('button').find(button => button.text() === 'common.cancel')!.trigger('click')
    await openDialog(wrapper)
    await enablePlatform(wrapper, 'openai')
    resolveSync({ models: ['old'] })
    await flushPromises()
    expect(wrapper.find('.pricing-entry').exists()).toBe(false)
    expect(showSuccess).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it.each([
    ['openai', true],
    ['opencode_go', true],
    ['typesafe', true],
    ['command_code', false],
    ['cline', false]
  ] as const)('offers pricing model sync for %s only when its pricing catalog exists', async (platform, expected) => {
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, platform)

    expect(visibleSyncButtons(wrapper)).toHaveLength(expected ? 1 : 0)
    expect(syncPricingModels).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('reacts to a new platform gaining a pricing catalog', async () => {
    const platform = { id: 'acme_router', display_name: 'Acme Router', gateway: 'openai' as const, cn_provider: false }
    setPlatformCatalog({
      ...BUILTIN_PLATFORM_CATALOG,
      platforms: [...BUILTIN_PLATFORM_CATALOG.platforms, platform]
    })
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, platform.id)
    expect(visibleSyncButtons(wrapper)).toHaveLength(0)

    setPlatformCatalog({
      ...BUILTIN_PLATFORM_CATALOG,
      platforms: [...BUILTIN_PLATFORM_CATALOG.platforms, { ...platform, litellm_provider: 'acme' }]
    })
    await flushPromises()
    expect(visibleSyncButtons(wrapper)).toHaveLength(1)
    wrapper.unmount()
  })

  it('blocks additional syncs while one request is in flight and adds its models once', async () => {
    let resolveSync!: (value: { models: string[] }) => void
    syncPricingModels.mockReturnValue(new Promise(resolve => { resolveSync = resolve }))
    const wrapper = mountView()
    await openDialog(wrapper)
    await enablePlatform(wrapper, 'openai')
    await visibleSyncButtons(wrapper)[0].trigger('click')
    await visibleSyncButtons(wrapper)[0].trigger('click')
    await enablePlatform(wrapper, 'opencode_go')

    expect(visibleSyncButtons(wrapper)[0].attributes('disabled')).toBeDefined()
    await visibleSyncButtons(wrapper)[0].trigger('click')
    expect(syncPricingModels).toHaveBeenCalledOnce()
    expect(syncPricingModels).toHaveBeenCalledWith('openai')

    resolveSync({ models: ['gpt-latest'] })
    await flushPromises()
    expect(wrapper.findAll('.pricing-entry')).toHaveLength(1)
    expect(wrapper.get('.pricing-entry').text()).toBe('gpt-latest')
    expect(visibleSyncButtons(wrapper)[0].attributes('disabled')).toBeUndefined()
    expect(showError).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
