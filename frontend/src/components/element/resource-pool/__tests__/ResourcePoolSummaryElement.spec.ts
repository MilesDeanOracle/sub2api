import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import type { AdminGroup } from '@/types'
import ResourcePoolSummaryElement from '../ResourcePoolSummaryElement.vue'

const { del, showError, showSuccess } = vi.hoisted(() => ({
  del: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, params?: { name: string }) => params?.name ?? key }) }))
vi.mock('@/api/admin/channelMonitor', () => ({ channelMonitorAPI: { del } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))

beforeEach(() => vi.clearAllMocks())

function renderMonitors() {
  return mount(ResourcePoolSummaryElement, {
    props: {
      group: { id: 7, name: 'GPT主池', platform: 'openai' } as AdminGroup,
      monitorEnabled: true,
      monitors: [
        { id: 51, name: 'GPT主池', primary_model: 'alpha', enabled: true },
        { id: 52, name: 'GPT主池', primary_model: 'beta', enabled: false }
      ]
    },
    global: {
      stubs: {
        PlatformIcon: true, Icon: true, Toggle: true, ElButton: true, ElIcon: true,
        BaseDialog: { template: '<div role="dialog"><slot/><slot name="footer"/></div>' }
      }
    }
  })
}

it('confirms deletion of a single monitor by ID and allows cancellation', async () => {
  const wrapper = renderMonitors()
  expect(wrapper.get('[data-testid="pool-monitor-51"]').text()).toContain('alpha')
  expect(wrapper.get('[data-testid="pool-monitor-52"]').text()).toContain('resourcePool.monitor.stopped')
  await wrapper.get('[data-testid="pool-monitor-52"] button').trigger('click')
  expect(wrapper.get('[role="dialog"]').text()).toContain('GPT主池 · beta (#52)')
  expect(del).not.toHaveBeenCalled()
  await wrapper.get('[role="dialog"] button:first-child').trigger('click')
  expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  expect(del).not.toHaveBeenCalled()
  await wrapper.get('[data-testid="pool-monitor-51"] button').trigger('click')
  await wrapper.get('[role="dialog"] button:last-child').trigger('click')
  await flushPromises()
  expect(del).toHaveBeenCalledTimes(1)
  expect(del).toHaveBeenCalledWith(51)
  expect(wrapper.emitted('monitor-deleted')).toEqual([[51]])
  expect(showSuccess).toHaveBeenCalledOnce()
})

it('keeps the pill on failure and drops pending confirmation when switching groups', async () => {
  const wrapper = renderMonitors()
  del.mockRejectedValueOnce(new Error('failed'))
  await wrapper.get('[data-testid="pool-monitor-52"] button').trigger('click')
  await wrapper.get('[role="dialog"] button:last-child').trigger('click')
  await flushPromises()
  expect(showError).toHaveBeenCalledWith('failed')
  expect(wrapper.emitted('monitor-deleted')).toBeUndefined()
  await wrapper.get('[data-testid="pool-monitor-52"] button').trigger('click')
  await wrapper.setProps({ group: { id: 8, name: '备用池' } as AdminGroup })
  expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  await wrapper.setProps({ monitorEnabled: false })
  expect(wrapper.find('[data-testid="pool-monitor-52"]').exists()).toBe(false)
})

it('places the V1 add action directly after the selected group heading', async () => {
  const group = { id: 7, name: 'GPT主池', platform: 'openai' } as AdminGroup
  const wrapper = mount(ResourcePoolSummaryElement, {
    props: { group, monitorEnabled: false },
    global: { stubs: { PlatformIcon: true, Icon: true, Toggle: true, ElButton: true, ElIcon: true } }
  })
  expect(wrapper.find('[data-testid^="pool-add-monitor-"]').exists()).toBe(false)
  await wrapper.setProps({ monitorEnabled: true })
  expect(wrapper.get('h2 + button').attributes('data-testid')).toBe('pool-add-monitor-7')
  await wrapper.setProps({ group: { ...group, id: 8, name: '备用池' } })
  expect(wrapper.get('h2').text()).toBe('备用池')
  await wrapper.get('h2 + button[data-testid="pool-add-monitor-8"]').trigger('click')
  expect(wrapper.emitted('action')).toEqual([['add-monitor']])
  await wrapper.setProps({ group: null })
  expect(wrapper.find('[data-testid^="pool-add-monitor-"]').exists()).toBe(false)
})
