import { flushPromises, mount } from '@vue/test-utils'
import { ElTable, ElTableColumn } from 'element-plus'
import { describe, expect, it, vi } from 'vitest'
import type { AccountListItem, AdminGroup } from '@/types'
import ResourcePoolAccountsElement from '../ResourcePoolAccountsElement.vue'
import ResourcePoolProfitMargin from '../ResourcePoolProfitMargin.vue'

vi.mock('@/api/admin', () => ({
  accountsAPI: {
    getBatchTodayStats: async () => ({ stats: {} }),
    getUpstreamBillingProbeSettings: async () => ({ enabled: true })
  }
}))

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))

describe('ResourcePoolAccountsElement profit column', () => {
  it('uses the selected group for every account and includes both orange thresholds', async () => {
    const accounts = [0.8499, 0.85, 0.9, 0.9001].map((rate_multiplier, id) => ({
      id: id + 1, platform: 'openai', name: String(id), rate_multiplier
    })) as AccountListItem[]
    const wrapper = mount(ResourcePoolAccountsElement, {
      props: {
        accounts, total: accounts.length, page: 1, pageSize: 20, loading: false,
        filters: { search: '', status: '', platform: '', type: '' },
        availableGroups: [
          { id: 1, rate_multiplier: 0.5 },
          { id: 2, rate_multiplier: 1 },
          { id: 3, rate_multiplier: 0 }
        ] as AdminGroup[],
        groupId: 2
      },
      global: {
        components: { ElTable, ElTableColumn },
        directives: { loading: () => undefined },
        stubs: {
          ElInput: true, ElSelect: true, ElOption: true, ElIcon: true, ElButton: true,
          ElSwitch: true, ElTooltip: true, ElPagination: true, ElEmpty: true,
          AccountActionMenu: true, AccountPriorityCell: true, ResourcePoolMembershipCell: true
        }
      }
    })
    await flushPromises()
    const margins = () => wrapper.findAllComponents(ResourcePoolProfitMargin)
    expect(margins().map(cell => cell.text())).toEqual(['15.01%', '15.00%', '10.00%', '9.99%'])
    expect(margins()[0].classes()).toContain('text-green-800')
    expect(margins()[1].classes()).toContain('text-orange-600')
    expect(margins()[2].classes()).toContain('text-orange-600')
    expect(margins()[3].classes()).toContain('text-red-600')

    await wrapper.setProps({ groupId: 1 })
    expect(margins()[1].text()).toBe('-70.00%')
    await wrapper.setProps({ groupId: 3 })
    expect(margins()[1].text()).toBe('—')
    await wrapper.setProps({ groupId: undefined })
    await flushPromises()
    expect(margins()).toHaveLength(0)
    wrapper.unmount()
  })
})
