import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import OperationsFundMonitoringView from '../OperationsFundMonitoringView.vue'

const { getFundGroups, updateFundGroup, showError, showSuccess } = vi.hoisted(() => ({
  getFundGroups: vi.fn(), updateFundGroup: vi.fn(), showError: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('@/api/admin/operations', () => ({ getFundGroups, updateFundGroup }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string, params?: { count?: number }) =>
    key === 'operations.funds.representativeCount' ? `代表账号 ${params?.count} 条` : key })
}))

async function render() {
  const wrapper = mount(OperationsFundMonitoringView, { global: { stubs: { Icon: true, LoadingSpinner: true } } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.resetAllMocks()
  const first = { id: 1, name: 'Primary', upstream_rate: 0, schedulable: true, groups: ['A', 'B'], can_represent: true }
  getFundGroups.mockResolvedValue([
    { base_url: 'https://example.org', alias: 'North', representative_id: 1, accounts: [
      first, { ...first, id: 2, name: 'Backup', upstream_rate: 0.75, schedulable: false },
      { ...first, id: 3, name: 'Other', upstream_rate: null, can_represent: false }
    ] },
    { base_url: 'https://example.com', alias: '', representative_id: 0, accounts: [{ ...first, id: 4, name: 'South' }] }
  ])
})

describe('OperationsFundMonitoringView', () => {
  it('starts collapsed and updates the representative count even after closing the group', async () => {
    const wrapper = await render()
    const [north, south] = wrapper.findAll('h3 button')
    expect(wrapper.findAll('table')).toHaveLength(0)
    expect(north.attributes('aria-expanded')).toBe('false')
    expect(north.text()).toContain('代表账号 1 条')
    expect(south.text()).toContain('代表账号 0 条')
    await south.trigger('click')
    expect(south.attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('table')).toHaveLength(1)
    expect(wrapper.get('tbody').text()).toContain('South')
    expect(updateFundGroup).not.toHaveBeenCalled()
    await wrapper.get('tbody button').trigger('click')
    await flushPromises()
    await south.trigger('click')
    expect(south.text()).toContain('代表账号 1 条')
    expect(south.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('table').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows a read-only account table per upstream and keeps all members when searching', async () => {
    const wrapper = await render()
    for (const toggle of wrapper.findAll('h3 button')) await toggle.trigger('click')
    expect(wrapper.findAll('table')).toHaveLength(2)
    await wrapper.get('input[type="search"]').setValue('backup')
    expect(wrapper.findAll('table')).toHaveLength(1)
    expect(wrapper.findAll('th').map(th => th.text())).toEqual([
      'common.name', 'operations.funds.rate', 'operations.funds.scheduling', 'operations.funds.groups', 'common.actions'
    ])
    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0].findAll('td').map(td => td.text())).toEqual(['Primary', '0×', 'common.enabled', 'AB', 'operations.funds.representative'])
    expect(rows[1].text()).toContain('0.75×')
    expect(rows[1].text()).toContain('common.disabled')
    expect(rows[1].findAll('button')).toHaveLength(1)
    expect(rows[1].get('button').text()).toBe('operations.funds.select')
    expect(rows[2].get('button').attributes('disabled')).toBeDefined()
    expect(wrapper.find('tbody :is(input, select, a)').exists()).toBe(false)
    wrapper.unmount()
  })

  it('replaces only the selected upstream’s representative after a successful save', async () => {
    const wrapper = await render()
    for (const toggle of wrapper.findAll('h3 button')) await toggle.trigger('click')
    const rows = wrapper.findAll('tbody tr')
    updateFundGroup.mockRejectedValueOnce(new Error('stale'))
    await rows[1].get('button').trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalled()
    expect(rows[0].text()).toContain('operations.funds.representative')
    await rows[1].get('button').trigger('click')
    await flushPromises()
    expect(updateFundGroup).toHaveBeenCalledWith('https://example.org', 2, { representative: true })
    expect(rows[0].text()).toContain('operations.funds.select')
    expect(rows[1].text()).toContain('operations.funds.representative')
    expect(rows[3].text()).toContain('operations.funds.select')
    expect(wrapper.get('h3').text()).toContain('代表账号 1 条')
    wrapper.unmount()
  })

  it('edits and clears an upstream alias without changing the representative', async () => {
    const wrapper = await render()
    const header = wrapper.get('section header')
    for (const value of ['West', '']) {
      await header.get('header > button').trigger('click')
      await header.get('input').setValue(' ' + value + ' ')
      await header.get('form').trigger('submit')
      await flushPromises()
      expect(updateFundGroup).toHaveBeenLastCalledWith('https://example.org', 1, { alias: value })
      expect(header.get('h3').text()).toContain(value || 'https://example.org')
      expect(header.get('h3').text()).toContain('代表账号 1 条')
      expect(wrapper.find('table').exists()).toBe(false)
    }
    wrapper.unmount()
  })
})
