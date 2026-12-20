import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AffiliateRebateSimulationDrawer from '../AffiliateRebateSimulationDrawer.vue'
import type {
  AffiliateRebateConversionRule,
  AffiliateRebateSimulationResult,
} from '@/api/admin/operationsConsole'

const { affiliateRebateRules, simulateAffiliateRebate } = vi.hoisted(() => ({
  affiliateRebateRules: vi.fn(),
  simulateAffiliateRebate: vi.fn(),
}))

vi.mock('@/api/admin/operationsConsole', () => ({
  operationsApi: {
    affiliateRebateRules,
    simulateAffiliateRebate,
  },
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const rule: AffiliateRebateConversionRule = {
  user_id: 42,
  email: 'alice@example.com',
  username: 'alice',
  enabled: true,
  conversion_percent: 10,
  probability_percent: 100,
  threshold_amount: 10,
  rebate_rate_percent: 20,
  created_at: '2026-12-20T00:00:00Z',
  updated_at: '2026-12-20T01:00:00Z',
}

const result: AffiliateRebateSimulationResult = {
  user_id: 42,
  items: [
    {
      index: 1,
      recharge_amount: 5,
      conversion_eligible: false,
      converted: false,
      status: 'below_threshold',
      converted_base_amount: 5,
      reduction_amount: 0,
      conversion_percent: 10,
      probability_percent: 100,
      rebate_rate_percent: 20,
      rebate_amount: 1,
    },
    {
      index: 2,
      recharge_amount: 23,
      conversion_eligible: true,
      converted: true,
      status: 'converted',
      converted_base_amount: 2,
      reduction_amount: 21,
      conversion_percent: 10,
      probability_percent: 100,
      rebate_rate_percent: 20,
      rebate_amount: 0.4,
    },
    {
      index: 3,
      recharge_amount: 10,
      conversion_eligible: true,
      converted: true,
      status: 'converted_to_zero',
      converted_base_amount: 0,
      reduction_amount: 10,
      conversion_percent: 10,
      probability_percent: 100,
      rebate_rate_percent: 20,
      rebate_amount: 0,
    },
  ],
  summary: {
    count: 3,
    eligible_count: 2,
    below_threshold_count: 1,
    converted_count: 2,
    probability_missed_count: 0,
    zero_base_count: 1,
    original_base_total: 38,
    converted_base_total: 7,
    reduction_total: 31,
    reduction_rate: 81.58,
    average_recharge_amount: 12.67,
    actual_conversion_rate: 100,
    overall_conversion_rate: 66.67,
    configured_conversion_percent: 10,
    configured_probability_percent: 100,
    probability_deviation_percent: 0,
    threshold_amount: 10,
    rebate_rate_percent: 20,
    rebate_amount_total: 1.4,
  },
  report: {
    sample_sufficient: false,
    verdict: 'insufficient_sample',
    deviation_percent: 0,
    tolerance_percent: 10,
  },
}

function page<T>(items: T[]) {
  return { items, total: items.length, page: 1, page_size: 100, pages: 1 }
}

function mountDrawer(props: {
  show: boolean
  initialRule?: AffiliateRebateConversionRule | null
  rules?: AffiliateRebateConversionRule[]
}) {
  return mount(AffiliateRebateSimulationDrawer, {
    props,
    global: {
      stubs: {
        Teleport: true,
      },
    },
  })
}

beforeEach(() => {
  vi.resetAllMocks()
  affiliateRebateRules.mockResolvedValue(page([rule]))
  simulateAffiliateRebate.mockResolvedValue(result)
})

describe('Affiliate rebate simulation drawer', () => {
  it('validates N, runs simulation and renders results, summary and report', async () => {
    const wrapper = mountDrawer({ show: true, initialRule: rule, rules: [rule] })
    try {
      await flushPromises()
      expect(affiliateRebateRules).toHaveBeenCalledWith({ page: 1, page_size: 100, search: '' })
      expect((wrapper.get('[data-testid="affiliate-rebate-simulation-rule"]').element as HTMLSelectElement).value).toBe('42')
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-threshold"]').text()).toContain('operationsConsole.affiliateRebateThresholdAmount')
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-threshold"]').text()).toContain('10')
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-rebate-rate"]').text()).toContain('operationsConsole.affiliateRebateRebateRate')
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-rebate-rate"]').text()).toContain('20%')
      expect((wrapper.get('[data-testid="affiliate-rebate-simulation-count"]').element as HTMLInputElement).value).toBe('100')

      await wrapper.get('[data-testid="affiliate-rebate-simulation-count"]').setValue('1500')
      await wrapper.get('[data-testid="affiliate-rebate-simulation-form"]').trigger('submit')
      await flushPromises()
      expect(simulateAffiliateRebate).not.toHaveBeenCalled()
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-error"]').text()).toBe('operationsConsole.affiliateRebateSimulateCountInvalid')

      await wrapper.get('[data-testid="affiliate-rebate-simulation-count"]').setValue('50')
      await wrapper.get('[data-testid="affiliate-rebate-simulation-form"]').trigger('submit')
      await flushPromises()
      expect(simulateAffiliateRebate).toHaveBeenCalledWith({
        user_id: 42,
        conversion_percent: 10,
        probability_percent: 100,
        threshold_amount: 10,
        count: 50,
      })

      const rows = wrapper.findAll('[data-testid="affiliate-rebate-simulation-row"]')
      expect(rows).toHaveLength(3)
      expect(rows[0]!.text()).toContain('$5')
      expect(rows[0]!.text()).toContain('operationsConsole.affiliateRebateSimulateStatusBelowThreshold')
      expect(rows[0]!.get('[data-testid="affiliate-rebate-simulation-row-rebate"]').text()).toBe('$1')
      expect(rows[1]!.text()).toContain('$23')
      expect(rows[1]!.text()).toContain('$2')
      expect(rows[1]!.text()).toContain('$21')
      expect(rows[1]!.text()).toContain('operationsConsole.affiliateRebateSimulateStatusConverted')
      expect(rows[1]!.get('[data-testid="affiliate-rebate-simulation-row-rebate"]').text()).toBe('$0.4')
      expect(rows[2]!.text()).toContain('$10')
      expect(rows[2]!.text()).toContain('$0')
      expect(rows[2]!.text()).toContain('operationsConsole.affiliateRebateSimulateStatusConvertedToZero')
      expect(rows[2]!.get('[data-testid="affiliate-rebate-simulation-row-rebate"]').text()).toBe('$0')

      const summary = wrapper.get('[data-testid="affiliate-rebate-simulation-summary"]')
      expect(summary.text()).toContain('$38')
      expect(summary.text()).toContain('$7')
      expect(summary.text()).toContain('$31')
      expect(summary.text()).toContain('$1.4')
      expect(summary.text()).toContain('100%')

      const report = wrapper.get('[data-testid="affiliate-rebate-simulation-report"]')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportSample')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportRate')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportReduction')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportRebate')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportZero')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportVerdictInsufficient')
      expect(report.text()).toContain('operationsConsole.affiliateRebateSimulateReportNote')

      await wrapper.get('[data-testid="affiliate-rebate-simulation-close"]').trigger('click')
      expect(wrapper.emitted('close')).toHaveLength(1)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows validation when no rule exists and surfaces API errors', async () => {
    affiliateRebateRules.mockResolvedValueOnce(page([]))
    const emptyWrapper = mountDrawer({ show: true, rules: [] })
    try {
      await flushPromises()
      expect(emptyWrapper.get('[data-testid="affiliate-rebate-simulation-start"]').attributes('disabled')).toBeDefined()
      await emptyWrapper.get('[data-testid="affiliate-rebate-simulation-form"]').trigger('submit')
      await flushPromises()
      expect(emptyWrapper.get('[data-testid="affiliate-rebate-simulation-error"]').text()).toBe('operationsConsole.affiliateRebateSimulateRuleRequired')
    } finally {
      emptyWrapper.unmount()
    }

    simulateAffiliateRebate.mockRejectedValueOnce(new Error('simulation failed'))
    const wrapper = mountDrawer({ show: true, initialRule: rule, rules: [rule] })
    try {
      await flushPromises()
      await wrapper.get('[data-testid="affiliate-rebate-simulation-form"]').trigger('submit')
      await flushPromises()
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-error"]').text()).toContain('simulation failed')
      expect(wrapper.find('[data-testid="affiliate-rebate-simulation-row"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })
})
