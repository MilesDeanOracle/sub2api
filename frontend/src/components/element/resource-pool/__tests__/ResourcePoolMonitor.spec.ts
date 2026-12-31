import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import MonitorFormDialog from '@/components/admin/monitor/MonitorFormDialog.vue'

const { models, keys, createKey, createMonitor } = vi.hoisted(() => ({
  models: vi.fn(), keys: vi.fn(), createKey: vi.fn(), createMonitor: vi.fn()
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() })
}))
vi.mock('@/api/admin', () => ({
  adminAPI: {
    channelMonitor: { create: createMonitor },
    channelMonitorTemplate: { list: async () => ({ items: [] }) },
    channels: { syncGroupModels: models }
  }
}))
vi.mock('@/api/keys', () => ({ keysAPI: { list: keys, createMonitorKey: createKey } }))
vi.mock('@/api/groups', () => ({ userGroupsAPI: { getUserGroupRates: async () => ({}) } }))

const group = { id: 7, platform: 'openai', name: 'GPT主池' }
const key = { id: 8, name: '监控-GPT主池', key: 'sk-test-key', group_id: 7, status: 'active' }

function render(pool = true) {
  return mount(MonitorFormDialog, {
    props: { show: true, monitor: null, poolGroup: pool ? group : undefined },
    global: {
      stubs: {
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot/><slot name="footer"/></div>' },
        ElSelect: { props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot/></div>' },
        ElOption: { props: ['label'], template: '<span>{{ label }}</span>' },
        GroupBadge: true, ModelTagInput: true, Toggle: true, ProviderIcon: true, MonitorAdvancedRequestConfig: true
      }
    }
  })
}

async function openPicker(wrapper: ReturnType<typeof render>) {
  await wrapper.findAll('button').find(button => button.text() === 'admin.channelMonitor.form.useMyKey')!.trigger('click')
  await flushPromises()
}

describe('resource pool monitor', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    models.mockResolvedValue({ models: ['alpha', 'beta', 'alpha'] })
    keys.mockResolvedValue({ items: [], pages: 1 })
    createKey.mockResolvedValue(key)
  })

  it('uses the pool catalog, removes duplicate selections and submits a new group key', async () => {
    const wrapper = render()
    await flushPromises()
    expect(models).toHaveBeenCalledWith('openai', [7])
    const primary = wrapper.getComponent('[data-testid="pool-primary-model"]')
    const extras = wrapper.getComponent('[data-testid="pool-extra-models"]')
    expect(primary.text()).toBe('alphabeta')
    extras.vm.$emit('update:modelValue', ['alpha', 'beta'])
    primary.vm.$emit('update:modelValue', 'alpha')
    await flushPromises()
    expect(extras.text()).toBe('beta')
    await openPicker(wrapper)
    await wrapper.get('[data-testid="create-monitor-key"]').trigger('click')
    await flushPromises()
    expect(createKey).toHaveBeenCalledWith(7, undefined)
    await wrapper.get('form').trigger('submit')
    expect(createMonitor).toHaveBeenCalledWith(expect.objectContaining({
      name: group.name, group_name: group.name, provider: 'openai', endpoint: window.location.origin,
      primary_model: 'alpha', extra_models: ['beta'], api_key: key.key
    }))
  })

  it('filters all pages by group and rejects an active duplicate', async () => {
    keys.mockResolvedValueOnce({ items: [
      { ...key, name: 'wrong pool', group_id: 6 }, { ...key, name: 'expired', expires_at: '2020-01-01' }
    ], pages: 2 }).mockResolvedValueOnce({ items: [key], pages: 2 })
    createKey.mockRejectedValueOnce({ reason: 'MONITOR_KEY_EXISTS' })
    const wrapper = render()
    await openPicker(wrapper)
    expect(keys).toHaveBeenLastCalledWith(2, 100, { status: 'active', group_id: 7 })
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.get('tbody').text()).toContain(key.name)
    await wrapper.get('[data-testid="create-monitor-key"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('resourcePool.monitor.duplicateKey')
    await wrapper.get('tbody tr').trigger('click')
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe(key.key)
  })

  it('only replaces the specific old key after confirmation', async () => {
    createKey.mockRejectedValueOnce({ reason: 'MONITOR_KEY_REPLACE_REQUIRED', metadata: { replace_id: '45' } })
    const wrapper = render()
    await openPicker(wrapper)
    await wrapper.get('[data-testid="create-monitor-key"]').trigger('click')
    await flushPromises()
    expect(createKey).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="replace-monitor-key"]').trigger('click')
    await flushPromises()
    expect(createKey).toHaveBeenLastCalledWith(7, 45)
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe(key.key)
  })

  it('preserves free text and the original key picker outside resource pools', async () => {
    const wrapper = render(false)
    await openPicker(wrapper)
    expect(wrapper.find('input[data-testid="monitor-primary-model"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="create-monitor-key"]').exists()).toBe(false)
    expect(models).not.toHaveBeenCalled()
    expect(keys).toHaveBeenCalledWith(1, 100, { status: 'active' })
  })
})
