import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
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
  groupsGetAll,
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
  groupsGetAll: vi.fn(),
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
    deleteFailedModels
  }
}))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAll: groupsGetAll } } }))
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

function mountView() {
  return mount(OperationsAccountMaintenanceView, {
    global: {
      stubs: {
        teleport: true,
        Select: { props: ['modelValue'], template: '<div />' },
        SearchInput: { props: ['modelValue'], template: '<input />' },
        Pagination: true
      }
    }
  })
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
})
