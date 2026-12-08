import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import OperationsAccountMaintenanceView from '../OperationsAccountMaintenanceView.vue'
import type {
  AccountMaintenanceProbeReportSummary,
  AccountMaintenanceRow
} from '@/api/admin/accountMaintenance'

const {
  list,
  overallReport,
  pull,
  probe,
  models,
  reports,
  report,
  deleteFailedModels,
  blacklist,
  updateBlacklist,
  blacklistOptions,
  groupsGetAll,
  accountsUpdate,
  setSchedulable,
  showError,
  showSuccess,
  showWarning,
  showInfo
} = vi.hoisted(() => ({
  list: vi.fn(),
  overallReport: vi.fn(),
  pull: vi.fn(),
  probe: vi.fn(),
  models: vi.fn(),
  reports: vi.fn(),
  report: vi.fn(),
  deleteFailedModels: vi.fn(),
  blacklist: vi.fn(),
  updateBlacklist: vi.fn(),
  blacklistOptions: vi.fn(),
  groupsGetAll: vi.fn(),
  accountsUpdate: vi.fn(),
  setSchedulable: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  showWarning: vi.fn(),
  showInfo: vi.fn()
}))

vi.mock('@/api/admin/accountMaintenance', () => ({
  accountMaintenanceAPI: {
    list,
    overallReport,
    pull,
    probe,
    models,
    reports,
    report,
    deleteFailedModels,
    blacklist,
    updateBlacklist,
    blacklistOptions
  }
}))
vi.mock('@/api/admin', () => ({
  adminAPI: { groups: { getAll: groupsGetAll }, accounts: { setSchedulable } }
}))
// The inline priority editor saves through the account API directly.
vi.mock('@/api/admin/accounts', () => ({ update: accountsUpdate }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showSuccess, showWarning, showInfo })
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const row: AccountMaintenanceRow = {
  id: 1,
  name: 'Account A',
  platform: 'openai',
  type: 'apikey',
  rate_multiplier: 1.25,
  priority: 10,
  status: 'active',
  schedulable: true,
  rate_limit_reset_at: null,
  temp_unschedulable_until: null,
  overload_until: null,
  expires_at: null,
  groups: [{ id: 7, name: 'Group A' }],
  last_pull_at: '2026-01-01T00:00:00Z',
  last_pull_status: 'success',
  last_probe_at: null,
  last_probe_status: '',
  probe_model_count: 0,
  probe_success_count: 0,
  probe_failure_count: 0,
  probe_skipped_count: 0,
  report_count: 1
}

const reportSummary: AccountMaintenanceProbeReportSummary = {
  id: 101,
  account_id: 1,
  status: 'partial',
  model_count: 2,
  success_count: 1,
  failure_count: 0,
  skipped_count: 1,
  started_at: '2026-01-02T00:00:00Z',
  finished_at: '2026-01-02T00:00:10Z',
  created_at: '2026-01-02T00:00:00Z'
}

const previousSummary: AccountMaintenanceProbeReportSummary = {
  ...reportSummary,
  id: 100,
  created_at: '2026-01-01T00:00:00Z',
  finished_at: '2026-01-01T00:00:10Z'
}

function reportDetail(id: number) {
  return {
    ...(id === 101 ? reportSummary : previousSummary),
    results: [
      { model: 'gpt-4o', status: 'success' as const, latency_ms: 12 },
      { model: 'gpt-image-1', status: 'skipped' as const, error: '非对话模型，已跳过' }
    ]
  }
}

// A named stub lets a test pick one select by its options and emit a new value.
const SelectStub = defineComponent({
  props: {
    modelValue: { type: [String, Number, Boolean], default: undefined },
    options: { type: Array, default: () => [] }
  },
  emits: ['update:modelValue'],
  template: '<div />'
})

function mountView() {
  return mount(OperationsAccountMaintenanceView, {
    global: {
      stubs: {
        teleport: true,
        Select: SelectStub,
        SearchInput: { props: ['modelValue'], template: '<input />' },
        Pagination: true
      }
    }
  })
}

function selectByOptionValue(wrapper: ReturnType<typeof mountView>, value: string | number) {
  const select = wrapper
    .findAllComponents(SelectStub)
    .find(component => component.props('options').some((option: { value: unknown }) => option.value === value))
  expect(select, `no select offers the option ${value}`).toBeTruthy()
  return select!
}

function submitFilters(wrapper: ReturnType<typeof mountView>) {
  return wrapper.get('form').trigger('submit')
}

beforeEach(() => {
  vi.resetAllMocks()
  groupsGetAll.mockResolvedValue([])
  list.mockResolvedValue({ items: [row], total: 1, page: 1, page_size: 20 })
  overallReport.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10 })
  models.mockResolvedValue({
    account_id: 1,
    account_name: 'Account A',
    count: 2,
    models: [
      { model: 'alias', upstream_model: 'upstream-alias', custom: true },
      { model: 'gpt-4o', upstream_model: 'gpt-4o', custom: false }
    ]
  })
  reports.mockResolvedValue([reportSummary])
  report.mockImplementation((_accountId: number, reportId: number) =>
    Promise.resolve(reportDetail(reportId))
  )
  deleteFailedModels.mockResolvedValue({
    deleted_count: 0,
    missing_count: 0,
    remaining_count: 0,
    models: []
  })
  pull.mockResolvedValue({ queued: 1, skipped: [] })
  probe.mockResolvedValue({ queued: 1, skipped: [] })
  blacklist.mockResolvedValue({ group_ids: [], account_ids: [] })
  accountsUpdate.mockResolvedValue({ ...row })
  setSchedulable.mockResolvedValue({ ...row })
  updateBlacklist.mockResolvedValue({ group_ids: [], account_ids: [] })
  blacklistOptions.mockResolvedValue({
    groups: [{ id: 7, name: 'Group A', accounts: [{ id: 1, name: 'Account A', platform: 'openai' }] }],
    ungrouped_accounts: []
  })
})

describe('Operations account maintenance', () => {
  it('renders account rows with the requested columns', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(list).toHaveBeenCalledWith(
        expect.objectContaining({ page: 1, page_size: 20, group_id: 0 })
      )
      expect(wrapper.findAll('[data-testid="account-maintenance-row"]')).toHaveLength(1)
      expect(wrapper.text()).toContain('Account A')
      expect(wrapper.text()).toContain('Group A')
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceLastPull')
      expect(wrapper.get('[data-testid="account-maintenance-report"]').attributes('disabled')).toBeUndefined()
    } finally {
      wrapper.unmount()
    }
  })

  it('queues pull and probe for a single account', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-pull"]').trigger('click')
      await flushPromises()
      expect(pull).toHaveBeenCalledWith([1])
      expect(showSuccess).toHaveBeenCalledWith('operationsConsole.accountMaintenancePullQueued')

      await wrapper.get('[data-testid="account-maintenance-probe"]').trigger('click')
      await flushPromises()
      expect(probe).toHaveBeenCalledWith([1], false)
      expect(showSuccess).toHaveBeenCalledWith('operationsConsole.accountMaintenanceProbeQueued')
    } finally {
      wrapper.unmount()
    }
  })

  it('queues selected accounts from the batch toolbar', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.findAll('tbody input[type="checkbox"]')[0]!.setValue(true)
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceBatchPull')

      const batchButton = wrapper
        .findAll('button')
        .find(button => button.text() === 'operationsConsole.accountMaintenanceBatchPull')
      expect(batchButton).toBeTruthy()
      await batchButton!.trigger('click')
      await flushPromises()
      expect(pull).toHaveBeenCalledWith([1])
    } finally {
      wrapper.unmount()
    }
  })

  it('enables auto-delete failed models for batch probes by default', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.findAll('tbody input[type="checkbox"]')[0]!.setValue(true)
      const autoDelete = wrapper.get('[data-testid="account-maintenance-auto-delete"]')
      expect((autoDelete.element as HTMLInputElement).checked).toBe(true)

      const batchProbeButton = wrapper
        .findAll('button')
        .find(button => button.text() === 'operationsConsole.accountMaintenanceBatchProbe')
      expect(batchProbeButton).toBeTruthy()
      await batchProbeButton!.trigger('click')
      await flushPromises()
      expect(probe).toHaveBeenCalledWith([1], true)

      await autoDelete.setValue(false)
      await batchProbeButton!.trigger('click')
      await flushPromises()
      expect(probe).toHaveBeenLastCalledWith([1], false)
    } finally {
      wrapper.unmount()
    }
  })

  it('opens the overall report drawer with latest account reports', async () => {
    overallReport.mockResolvedValue({
      total: 2,
      page: 1,
      page_size: 10,
      items: [
        {
          account_id: 1,
          account_name: 'Account A',
          platform: 'openai',
          report: {
            ...reportSummary,
            failure_count: 1,
            results: [
              { model: 'gpt-4o', status: 'success' as const, latency_ms: 12 },
              { model: 'broken-model', status: 'failed' as const, error: 'upstream 500' }
            ]
          }
        },
        {
          account_id: 2,
          account_name: 'Account B',
          platform: 'openai',
          report: null
        }
      ]
    })
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-overall-report"]').trigger('click')
      await flushPromises()

      expect(overallReport).toHaveBeenCalledWith(
        expect.objectContaining({ page: 1, page_size: 10, group_id: 0 })
      )
      const drawer = wrapper.get('[data-testid="account-maintenance-overall-drawer"]')
      expect(drawer.text()).toContain('Account A')
      expect(drawer.text()).toContain('Account B')
      expect(drawer.text()).toContain('gpt-4o')
      expect(drawer.text()).toContain('broken-model')
      expect(drawer.text()).toContain('operationsConsole.accountMaintenanceOverallNoReport')

      await wrapper.get('[data-testid="account-maintenance-overall-only-failed"]').setValue(true)
      await flushPromises()
      expect(
        (wrapper.get('[data-testid="account-maintenance-overall-only-failed"]')
          .element as HTMLInputElement).checked
      ).toBe(true)
      expect(
        wrapper.get('[data-testid="account-maintenance-overall-drawer"]').text()
      ).not.toContain('gpt-4o')
      expect(drawer.text()).toContain('broken-model')
    } finally {
      wrapper.unmount()
    }
  })

  it('shows live probe progress in the row', async () => {
    list.mockResolvedValue({
      items: [
        {
          ...row,
          last_probe_status: 'running',
          probe_model_count: 10,
          probe_success_count: 3,
          probe_failure_count: 1,
          probe_skipped_count: 1
        }
      ],
      total: 1,
      page: 1,
      page_size: 20
    })
    const wrapper = mountView()
    try {
      await flushPromises()
      const progress = wrapper.get('[data-testid="account-maintenance-probe-progress"]')
      expect(progress.text()).toContain('5 / 10')
      expect(progress.text()).toContain('50%')
      expect(progress.get('.h-full').attributes('style')).toContain('width: 50%')
    } finally {
      wrapper.unmount()
    }
  })

  it('reads and displays the stored model whitelist', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-models"]').trigger('click')
      await flushPromises()
      expect(models).toHaveBeenCalledWith(1)
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceModelsTitle')
      expect(wrapper.text()).toContain('alias')
      expect(wrapper.text()).toContain('upstream-alias')
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceModelsCustom')
      expect(wrapper.text()).toContain('gpt-4o')
    } finally {
      wrapper.unmount()
    }
  })

  it('opens the latest report and switches to the previous one', async () => {
    reports.mockResolvedValue([reportSummary, previousSummary])
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-report"]').trigger('click')
      await flushPromises()
      expect(reports).toHaveBeenCalledWith(1)
      expect(report).toHaveBeenLastCalledWith(1, 101)
      expect(wrapper.text()).toContain('gpt-4o')
      expect(wrapper.text()).toContain('gpt-image-1')
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceReportTitle')

      const previousButton = wrapper
        .findAll('button')
        .find(button => button.text().includes('operationsConsole.accountMaintenanceReportPrevious'))
      expect(previousButton).toBeTruthy()
      await previousButton!.trigger('click')
      await flushPromises()
      expect(report).toHaveBeenLastCalledWith(1, 100)
    } finally {
      wrapper.unmount()
    }
  })

  it('deletes failed models from the account whitelist after confirmation', async () => {
    report.mockResolvedValue({
      ...reportSummary,
      failure_count: 1,
      results: [
        { model: 'broken-model', status: 'failed', error: 'upstream 500' },
        { model: 'gpt-4o', status: 'success', latency_ms: 12 }
      ]
    })
    deleteFailedModels.mockResolvedValue({
      deleted_count: 1,
      missing_count: 0,
      remaining_count: 1,
      models: ['broken-model']
    })
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-report"]').trigger('click')
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-delete-failed"]').trigger('click')
      await flushPromises()

      const confirmButton = wrapper
        .findAll('button')
        .find(button => button.text() === 'operationsConsole.accountMaintenanceDeleteFailedConfirmAction')
      expect(confirmButton).toBeTruthy()
      await confirmButton!.trigger('click')
      await flushPromises()

      expect(deleteFailedModels).toHaveBeenCalledWith(1, 101)
      expect(showSuccess).toHaveBeenCalledWith(
        'operationsConsole.accountMaintenanceDeleteFailedSuccess'
      )
    } finally {
      wrapper.unmount()
    }
  })

  it('disables the report button when there are no reports', async () => {
    list.mockResolvedValue({
      items: [{ ...row, report_count: 0 }],
      total: 1,
      page: 1,
      page_size: 20
    })
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(
        wrapper.get('[data-testid="account-maintenance-report"]').attributes('disabled')
      ).toBeDefined()
    } finally {
      wrapper.unmount()
    }
  })

  it('hides the blacklist badge when nothing is blacklisted', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      const entry = wrapper.get('[data-testid="account-maintenance-blacklist"]')
      expect(entry.text()).toBe('operationsConsole.accountMaintenanceBlacklist')
      expect(entry.attributes('title')).toBeUndefined()
      expect(wrapper.find('[data-testid="account-maintenance-blacklist-count"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="account-maintenance-blacklist-list"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('shows how many blacklist entries are saved', async () => {
    blacklist.mockResolvedValue({ group_ids: [7, 8], account_ids: [1] })
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(wrapper.get('[data-testid="account-maintenance-blacklist-count"]').text()).toBe('3')
      expect(wrapper.get('[data-testid="account-maintenance-blacklist"]').attributes('title')).toBe(
        'operationsConsole.accountMaintenanceBlacklistCount'
      )
    } finally {
      wrapper.unmount()
    }
  })

  it('opens the blacklist dialog with the selectable groups and accounts', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-blacklist"]').trigger('click')
      await flushPromises()

      expect(blacklistOptions).toHaveBeenCalledTimes(1)
      const dialog = wrapper.get('[data-testid="account-maintenance-blacklist-list"]')
      expect(dialog.text()).toContain('Group A')
      expect(dialog.text()).toContain('Account A')
    } finally {
      wrapper.unmount()
    }
  })

  it('saves the blacklist, closes the dialog and reloads the first page', async () => {
    updateBlacklist.mockResolvedValue({ group_ids: [7], account_ids: [] })
    const wrapper = mountView()
    try {
      await flushPromises()
      const loadsBefore = list.mock.calls.length
      await wrapper.get('[data-testid="account-maintenance-blacklist"]').trigger('click')
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-blacklist-group"]').setValue(true)
      await wrapper.get('[data-testid="account-maintenance-blacklist-save"]').trigger('click')
      await flushPromises()

      expect(updateBlacklist).toHaveBeenCalledWith({ group_ids: [7], account_ids: [] })
      expect(showSuccess).toHaveBeenCalledWith('operationsConsole.accountMaintenanceBlacklistSaved')
      expect(list.mock.calls.length).toBe(loadsBefore + 1)
      expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1 }))
      expect(wrapper.find('[data-testid="account-maintenance-blacklist-list"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="account-maintenance-blacklist-count"]').text()).toBe('1')
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps the dialog open when saving the blacklist fails', async () => {
    updateBlacklist.mockRejectedValue(new Error('save failed'))
    const wrapper = mountView()
    try {
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-blacklist"]').trigger('click')
      await flushPromises()
      await wrapper.get('[data-testid="account-maintenance-blacklist-save"]').trigger('click')
      await flushPromises()

      expect(showError).toHaveBeenCalled()
      expect(wrapper.find('[data-testid="account-maintenance-blacklist-list"]').exists()).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })

  it('still renders the table when the blacklist cannot be loaded', async () => {
    blacklist.mockRejectedValue(new Error('offline'))
    const wrapper = mountView()
    try {
      await flushPromises()
      expect(wrapper.findAll('[data-testid="account-maintenance-row"]')).toHaveLength(1)
      expect(wrapper.find('[data-testid="account-maintenance-blacklist-count"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('offers normal, partially abnormal and error as probe result filters', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      // Nothing selected yet: every account is listed, including the never-probed ones.
      expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ probe_status: '' }))
      expect(
        wrapper.get('[data-testid="account-maintenance-filter-probe-status"]').text()
      ).toContain('operationsConsole.accountMaintenanceProbeResult')

      expect(selectByOptionValue(wrapper, 'failed').props('options')).toEqual([
        { value: '', label: 'operationsConsole.accountMaintenanceProbeResultAll' },
        { value: 'success', label: 'operationsConsole.accountMaintenanceProbeResultNormal' },
        { value: 'partial', label: 'operationsConsole.accountMaintenanceProbeResultPartial' },
        { value: 'failed', label: 'operationsConsole.accountMaintenanceProbeResultError' }
      ])
    } finally {
      wrapper.unmount()
    }
  })

  it('sends probe_status with the list query and the overall report', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()

      selectByOptionValue(wrapper, 'failed').vm.$emit('update:modelValue', 'failed')
      await submitFilters(wrapper)
      await flushPromises()

      // Querying starts again from the first page, like the other filters.
      expect(list).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, page_size: 20, search: '', platform: '', group_id: 0, probe_status: 'failed' })
      )

      // The overall report follows whatever the table is filtered by.
      await wrapper.get('[data-testid="account-maintenance-overall-report"]').trigger('click')
      await flushPromises()
      expect(overallReport).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, page_size: 10, probe_status: 'failed' })
      )
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps the probe result filter out of the request until the query is submitted', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()

      selectByOptionValue(wrapper, 'partial').vm.$emit('update:modelValue', 'partial')
      await flushPromises()

      // Picking an option alone changes nothing; the list still shows the old result.
      expect(list.mock.calls.at(-1)?.[0]).toMatchObject({ probe_status: '' })
    } finally {
      wrapper.unmount()
    }
  })

  it('clears the probe result filter on reset', async () => {
    const wrapper = mountView()
    try {
      await flushPromises()
      selectByOptionValue(wrapper, 'failed').vm.$emit('update:modelValue', 'failed')
      await submitFilters(wrapper)
      await flushPromises()
      expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ probe_status: 'failed' }))

      const resetButton = wrapper
        .findAll('button')
        .find(button => button.text() === 'operationsConsole.accountMaintenanceReset')
      expect(resetButton).toBeTruthy()
      await resetButton!.trigger('click')
      await flushPromises()

      expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ probe_status: '' }))
      expect(selectByOptionValue(wrapper, 'failed').props('modelValue')).toBe('')
    } finally {
      wrapper.unmount()
    }
  })

  it('shows each account priority and saves an inline edit', async () => {
    // Like the real backend, the list reports whatever was last saved.
    let saved: AccountMaintenanceRow = { ...row }
    list.mockImplementation(() =>
      Promise.resolve({ items: [{ ...saved }], total: 1, page: 1, page_size: 20 })
    )
    accountsUpdate.mockImplementation(async (_id: number, updates: { priority: number }) => {
      saved = { ...saved, ...updates }
      return { ...saved }
    })
    const wrapper = mountView()
    try {
      await flushPromises()
      const cell = wrapper.get('[data-testid="account-priority-cell"]')
      expect(cell.get('[data-testid="account-priority-value"]').text()).toBe('10')
      expect(wrapper.text()).toContain('operationsConsole.accountMaintenancePriority')

      await cell.get('[data-testid="account-priority-value"]').trigger('click')
      await cell.get('[data-testid="account-priority-input"]').setValue('42')
      await cell.get('[data-testid="account-priority-input"]').trigger('keydown.enter')
      await flushPromises()

      expect(accountsUpdate).toHaveBeenCalledWith(1, { priority: 42 })
      expect(cell.get('[data-testid="account-priority-value"]').text()).toBe('42')
    } finally {
      wrapper.unmount()
    }
  })

  it('reports a failed priority save and keeps the previous value', async () => {
    accountsUpdate.mockRejectedValue(new Error('save failed'))
    const wrapper = mountView()
    try {
      await flushPromises()
      const cell = wrapper.get('[data-testid="account-priority-cell"]')
      await cell.get('[data-testid="account-priority-value"]').trigger('click')
      await cell.get('[data-testid="account-priority-input"]').setValue('42')
      await cell.get('[data-testid="account-priority-input"]').trigger('keydown.enter')
      await flushPromises()

      expect(showError).toHaveBeenCalledTimes(1)
      expect(cell.get('[data-testid="account-priority-value"]').text()).toBe('10')
    } finally {
      wrapper.unmount()
    }
  })

  it('pauses scheduling from the row and ignores clicks while saving', async () => {
    let saved: AccountMaintenanceRow = { ...row }
    list.mockImplementation(() =>
      Promise.resolve({ items: [{ ...saved }], total: 1, page: 1, page_size: 20 })
    )
    let finishSave!: (value: { schedulable: boolean }) => void
    setSchedulable.mockImplementation(
      () => new Promise<{ schedulable: boolean }>(resolve => { finishSave = resolve })
    )
    const wrapper = mountView()
    try {
      await flushPromises()
      const loadsBefore = list.mock.calls.length
      const toggle = wrapper.get('[data-testid="account-maintenance-schedulable"]')
      const stateText = () =>
        wrapper.get('[data-testid="account-maintenance-scheduling-state"]').text()
      expect(toggle.attributes('aria-checked')).toBe('true')
      expect(stateText()).toBe('operationsConsole.accountMaintenanceStatus.schedulable')
      expect(toggle.attributes('title')).toBe('operationsConsole.accountMaintenancePauseScheduling')

      // The switch follows the click at once; further clicks wait for the save.
      await toggle.trigger('click')
      await flushPromises()
      expect(setSchedulable).toHaveBeenCalledTimes(1)
      expect(setSchedulable).toHaveBeenCalledWith(1, false)
      expect(toggle.attributes('aria-checked')).toBe('false')
      expect(stateText()).toBe('operationsConsole.accountMaintenanceStatus.paused')
      expect(toggle.attributes('disabled')).toBeDefined()
      await toggle.trigger('click')
      expect(setSchedulable).toHaveBeenCalledTimes(1)

      saved = { ...saved, schedulable: false }
      finishSave({ schedulable: false })
      await flushPromises()
      expect(toggle.attributes('disabled')).toBeUndefined()
      expect(toggle.attributes('aria-checked')).toBe('false')
      expect(toggle.attributes('title')).toBe('operationsConsole.accountMaintenanceResumeScheduling')
      // The row is re-read after saving so no older response can undo the change.
      expect(list).toHaveBeenCalledTimes(loadsBefore + 1)
    } finally {
      wrapper.unmount()
    }
  })

  it('puts the switch back when pausing scheduling fails', async () => {
    setSchedulable.mockRejectedValue(new Error('offline'))
    const wrapper = mountView()
    try {
      await flushPromises()
      const loadsBefore = list.mock.calls.length
      const toggle = wrapper.get('[data-testid="account-maintenance-schedulable"]')
      await toggle.trigger('click')
      await flushPromises()

      expect(showError).toHaveBeenCalledTimes(1)
      expect(toggle.attributes('aria-checked')).toBe('true')
      expect(
        wrapper.get('[data-testid="account-maintenance-scheduling-state"]').text()
      ).toBe('operationsConsole.accountMaintenanceStatus.schedulable')
      expect(toggle.attributes('disabled')).toBeUndefined()
      expect(list).toHaveBeenCalledTimes(loadsBefore)
    } finally {
      wrapper.unmount()
    }
  })
})
