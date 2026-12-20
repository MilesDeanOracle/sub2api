import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import OperationsAffiliateRebateView from '../OperationsAffiliateRebateView.vue'
import type {
  AffiliateRebateConversionLog,
  AffiliateRebateConversionRule,
} from '@/api/admin/operationsConsole'

const {
  affiliateRebateRules,
  lookupAffiliateRebateUsers,
  saveAffiliateRebateRule,
  deleteAffiliateRebateRule,
  affiliateRebateLogs,
  simulateAffiliateRebate,
  showError,
  showSuccess,
} = vi.hoisted(() => ({
  affiliateRebateRules: vi.fn(),
  lookupAffiliateRebateUsers: vi.fn(),
  saveAffiliateRebateRule: vi.fn(),
  deleteAffiliateRebateRule: vi.fn(),
  affiliateRebateLogs: vi.fn(),
  simulateAffiliateRebate: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/operationsConsole', () => ({
  operationsApi: {
    affiliateRebateRules,
    lookupAffiliateRebateUsers,
    saveAffiliateRebateRule,
    deleteAffiliateRebateRule,
    affiliateRebateLogs,
    simulateAffiliateRebate,
  },
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const rule: AffiliateRebateConversionRule = {
  user_id: 42,
  email: 'alice@example.com',
  username: 'alice',
  enabled: true,
  conversion_percent: 10,
  probability_percent: 50,
  threshold_amount: 10,
  rebate_rate_percent: 20,
  created_at: '2026-12-20T00:00:00Z',
  updated_at: '2026-12-20T01:00:00Z',
}

const log: AffiliateRebateConversionLog = {
  id: 7,
  ledger_id: 11,
  inviter_user_id: 42,
  inviter_email: 'alice@example.com',
  inviter_username: 'alice',
  invitee_user_id: 43,
  invitee_email: 'bob@example.com',
  invitee_username: 'bob',
  source_type: 'payment_order',
  source_order_id: 88,
  source_ref_id: null,
  original_base_amount: 23,
  converted_base_amount: 2,
  conversion_percent: 10,
  probability_percent: 50,
  rebate_rate_percent: 20,
  rebate_amount: 0.4,
  created_at: '2026-12-20T02:00:00Z',
}

function page<T>(items: T[]) {
  return { items, total: items.length, page: 1, page_size: 20, pages: 1 }
}

const SearchInputStub = {
  props: ['modelValue', 'placeholder', 'debounceMs'],
  emits: ['update:modelValue', 'search'],
  template: `<div><input :value="modelValue" :placeholder="placeholder" @input="$emit('update:modelValue', $event.target.value); $emit('search', $event.target.value)" /></div>`,
}

const BaseDialogStub = {
  props: ['show', 'title', 'width'],
  emits: ['close'],
  template: '<div v-if="show"><slot /></div>',
}

const ConfirmDialogStub = {
  props: ['show', 'title', 'message', 'danger'],
  emits: ['confirm', 'cancel'],
  template: `<div v-if="show"><button data-testid="affiliate-rebate-confirm-delete" @click="$emit('confirm')">confirm</button></div>`,
}

const SimulationDrawerStub = {
  props: ['show', 'initialRule', 'rules'],
  emits: ['close'],
  template: `<div v-if="show" data-testid="affiliate-rebate-simulation-drawer-stub" :data-rule-id="initialRule?.user_id ?? ''" />`,
}

beforeEach(() => {
  vi.resetAllMocks()
  affiliateRebateRules.mockResolvedValue(page([rule]))
  affiliateRebateLogs.mockResolvedValue(page([log]))
  lookupAffiliateRebateUsers.mockResolvedValue([{ id: 42, email: 'alice@example.com', username: 'alice' }])
  saveAffiliateRebateRule.mockImplementation(async (userID: number, input: Partial<AffiliateRebateConversionRule>) => ({
    ...rule,
    user_id: userID,
    enabled: input.enabled ?? rule.enabled,
    conversion_percent: input.conversion_percent ?? rule.conversion_percent,
    probability_percent: input.probability_percent ?? rule.probability_percent,
    threshold_amount: input.threshold_amount ?? rule.threshold_amount,
  }))
  deleteAffiliateRebateRule.mockResolvedValue({ user_id: 42 })
})

function mountView(): VueWrapper {
  return mount(OperationsAffiliateRebateView, {
    global: {
      stubs: {
        SearchInput: SearchInputStub,
        BaseDialog: BaseDialogStub,
        ConfirmDialog: ConfirmDialogStub,
        AffiliateRebateSimulationDrawer: SimulationDrawerStub,
      },
    },
  })
}

describe('Operations affiliate rebate conversion view', () => {
  it('loads and displays rules', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(affiliateRebateRules).toHaveBeenCalledWith({ page: 1, page_size: 20, search: '' })
      const rows = wrapper.findAll('[data-testid="affiliate-rebate-rule-row"]')
      expect(rows).toHaveLength(1)
      expect(rows[0]!.text()).toContain('alice@example.com')
      expect(rows[0]!.text()).toContain('10%')
      expect(rows[0]!.text()).toContain('50%')
      expect(rows[0]!.get('[data-testid="affiliate-rebate-rule-threshold"]').text()).toBe('10')
      expect(rows[0]!.get('[data-testid="affiliate-rebate-rule-rebate-rate"]').text()).toBe('20%')
    } finally {
      wrapper.unmount()
    }
  })

  it('adds a rule by selecting a searched user and validating percent inputs', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="affiliate-rebate-add-rule"]').trigger('click')
      await wrapper.get('[data-testid="affiliate-rebate-user-search"] input').setValue('ali')
      await flushPromises()
      expect(lookupAffiliateRebateUsers).toHaveBeenCalledWith('ali')
      const userButton = wrapper.findAll('button').find(button => button.text().includes('alice@example.com'))
      expect(userButton).toBeTruthy()
      await userButton!.trigger('click')

      await wrapper.get('[data-testid="affiliate-rebate-conversion-input"]').setValue('150')
      await wrapper.get('[data-testid="affiliate-rebate-rule-form"]').trigger('submit')
      await flushPromises()
      expect(saveAffiliateRebateRule).not.toHaveBeenCalled()
      expect(wrapper.get('[data-testid="affiliate-rebate-dialog-error"]').text()).toBe('operationsConsole.affiliateRebatePercentInvalid')

      await wrapper.get('[data-testid="affiliate-rebate-conversion-input"]').setValue('10')
      await wrapper.get('[data-testid="affiliate-rebate-probability-input"]').setValue('50')
      await wrapper.get('[data-testid="affiliate-rebate-threshold-input"]').setValue('0')
      await wrapper.get('[data-testid="affiliate-rebate-rule-form"]').trigger('submit')
      await flushPromises()
      expect(saveAffiliateRebateRule).not.toHaveBeenCalled()
      expect(wrapper.get('[data-testid="affiliate-rebate-dialog-error"]').text()).toBe('operationsConsole.affiliateRebateThresholdInvalid')

      await wrapper.get('[data-testid="affiliate-rebate-threshold-input"]').setValue('15.5')
      await wrapper.get('[data-testid="affiliate-rebate-rule-form"]').trigger('submit')
      await flushPromises()
      expect(saveAffiliateRebateRule).toHaveBeenCalledWith(42, {
        enabled: true,
        conversion_percent: 10,
        probability_percent: 50,
        threshold_amount: 15.5,
      })
      expect(showSuccess).toHaveBeenCalledWith('operationsConsole.affiliateRebateSaved')
    } finally {
      wrapper.unmount()
    }
  })

  it('toggles and deletes an existing rule', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      const row = wrapper.get('[data-testid="affiliate-rebate-rule-row"]')
      await row.get('button[role="switch"]').trigger('click')
      await flushPromises()
      expect(saveAffiliateRebateRule).toHaveBeenCalledWith(42, {
        enabled: false,
        conversion_percent: 10,
        probability_percent: 50,
        threshold_amount: 10,
      })

      await row.get('[data-testid="affiliate-rebate-delete-rule"]').trigger('click')
      await wrapper.get('[data-testid="affiliate-rebate-confirm-delete"]').trigger('click')
      await flushPromises()
      expect(deleteAffiliateRebateRule).toHaveBeenCalledWith(42)
      expect(showSuccess).toHaveBeenCalledWith('operationsConsole.affiliateRebateDeleted')
    } finally {
      wrapper.unmount()
    }
  })

  it('loads conversion logs and applies filters', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="affiliate-rebate-logs-tab"]').trigger('click')
      await flushPromises()
      expect(affiliateRebateLogs).toHaveBeenCalled()
      const rows = wrapper.findAll('[data-testid="affiliate-rebate-log-row"]')
      expect(rows).toHaveLength(1)
      expect(rows[0]!.text()).toContain('alice@example.com')
      expect(rows[0]!.text()).toContain('bob@example.com')
      expect(rows[0]!.text()).toContain('23')
      expect(rows[0]!.text()).toContain('$0.4')

      const sourceSelect = wrapper.find('select')
      await sourceSelect.setValue('redeem_code')
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      const lastCall = affiliateRebateLogs.mock.calls[affiliateRebateLogs.mock.calls.length - 1]![0]
      expect(lastCall.source_type).toBe('redeem_code')
      expect(lastCall.page).toBe(1)
      expect(lastCall.timezone).toBeTruthy()
    } finally {
      wrapper.unmount()
    }
  })

  it('opens the simulation drawer from the toolbar and a rule row', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="affiliate-rebate-simulate"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-drawer-stub"]').attributes('data-rule-id')).toBe('')

      await wrapper.get('[data-testid="affiliate-rebate-simulate-rule"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="affiliate-rebate-simulation-drawer-stub"]').attributes('data-rule-id')).toBe('42')
    } finally {
      wrapper.unmount()
    }
  })
})
