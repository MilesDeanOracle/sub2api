<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTimeToMinute } from '@/utils/format'
import { formatMultiplier, multiplierBadgeClass } from '@/utils/publicTransitFormat'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import { adminAPI } from '@/api/admin'
import type { Account } from '@/types'
import {
  accountMaintenanceAPI,
  type AccountMaintenanceBlacklist,
  type AccountMaintenanceBlacklistOptions,
  type AccountMaintenanceEnqueueResult,
  type AccountMaintenanceModelList,
  type AccountMaintenanceModelResult,
  type AccountMaintenanceOverallReportPage,
  type AccountMaintenanceProbeReport,
  type AccountMaintenanceProbeReportSummary,
  type AccountMaintenanceRow
} from '@/api/admin/accountMaintenance'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import AccountPriorityCell from '@/components/account/AccountPriorityCell.vue'
import AccountMaintenanceBlacklistDialog from './AccountMaintenanceBlacklistDialog.vue'

type SchedulingState =
  | 'schedulable'
  | 'paused'
  | 'rate_limited'
  | 'temp_unschedulable'
  | 'overloaded'
  | 'expired'
  | 'error'
  | 'inactive'
type ActionKind = 'pull' | 'probe'

const { t } = useI18n()
const app = useAppStore()

const rows = ref<AccountMaintenanceRow[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const loadError = ref('')
const selectedIds = ref<number[]>([])
const actioning = ref<ActionKind | null>(null)
const autoDeleteFailedModels = ref(true)
const groups = ref<Array<{ id: number; name: string }>>([])

const draftSearch = ref('')
const draftPlatform = ref<string | number | boolean | null>('')
const draftGroupId = ref<string | number | boolean | null>(0)
const draftProbeStatus = ref<string | number | boolean | null>('')
const appliedQuery = reactive({ search: '', platform: '', groupId: 0, probeStatus: '' })

let loadVersion = 0
let timer: ReturnType<typeof setInterval> | undefined

const reportOpen = ref(false)
const reportAccount = ref<AccountMaintenanceRow | null>(null)
const reportSummaries = ref<AccountMaintenanceProbeReportSummary[]>([])
const reportActiveId = ref<number | null>(null)
const reportDetail = ref<AccountMaintenanceProbeReport | null>(null)
const reportLoading = ref(false)
const reportDetailLoading = ref(false)
const reportError = ref('')
let reportVersion = 0
let reportSelectionVersion = 0

const deleteFailedOpen = ref(false)
const deleteFailedLoading = ref(false)

const modelsOpen = ref(false)
const modelsAccount = ref<AccountMaintenanceRow | null>(null)
const modelList = ref<AccountMaintenanceModelList | null>(null)
const modelsLoading = ref(false)
const modelsError = ref('')
const modelSearch = ref('')
let modelsVersion = 0

const overallOpen = ref(false)
const overallPage = ref(1)
const overallPageSize = ref(10)
const overallData = ref<AccountMaintenanceOverallReportPage | null>(null)
const overallLoading = ref(false)
const overallError = ref('')
const overallOnlyFailed = ref(false)
let overallVersion = 0

const blacklistOpen = ref(false)
const blacklist = ref<AccountMaintenanceBlacklist>({ group_ids: [], account_ids: [] })
const blacklistOptions = ref<AccountMaintenanceBlacklistOptions | null>(null)
const blacklistLoading = ref(false)
const blacklistError = ref('')
const blacklistSaving = ref(false)
let blacklistVersion = 0

function normalizeBlacklist(
  value: AccountMaintenanceBlacklist | undefined
): AccountMaintenanceBlacklist {
  return { group_ids: value?.group_ids ?? [], account_ids: value?.account_ids ?? [] }
}

const blacklistCount = computed(
  () => blacklist.value.group_ids.length + blacklist.value.account_ids.length
)
const blacklistTitle = computed(() =>
  blacklistCount.value > 0
    ? t('operationsConsole.accountMaintenanceBlacklistCount', {
        groups: blacklist.value.group_ids.length,
        accounts: blacklist.value.account_ids.length
      })
    : undefined
)

const platformOptions = computed(() => [
  { value: '', label: t('operationsConsole.accountMaintenanceAllPlatforms') },
  ...CONCRETE_PLATFORM_OPTIONS.map(option => ({ ...option }))
])

const groupOptions = computed(() => [
  { value: 0, label: t('operationsConsole.accountMaintenanceAllGroups') },
  { value: -1, label: t('operationsConsole.ungrouped') },
  ...groups.value.map(group => ({ value: group.id, label: group.name }))
])

// "Probe result" is the outcome of the account's most recent probe run, which is
// what the table's 最近探测 column shows. Values match the backend probe_status filter.
const probeStatusOptions = computed(() => [
  { value: '', label: t('operationsConsole.accountMaintenanceProbeResultAll') },
  {
    value: 'success',
    label: t('operationsConsole.accountMaintenanceProbeResultNormal')
  },
  {
    value: 'partial',
    label: t('operationsConsole.accountMaintenanceProbeResultPartial')
  },
  { value: 'failed', label: t('operationsConsole.accountMaintenanceProbeResultError') }
])

const selectedSet = computed(() => new Set(selectedIds.value))
const selectedCount = computed(() => selectedIds.value.length)
const allPageSelected = computed(
  () => rows.value.length > 0 && rows.value.every(row => selectedSet.value.has(row.id))
)

const reportOptions = computed(() =>
  reportSummaries.value.map((summary, index) => ({
    summary,
    label:
      index === 0
        ? t('operationsConsole.accountMaintenanceReportLatest')
        : t('operationsConsole.accountMaintenanceReportPrevious'),
    time: formatDateTimeToMinute(summary.finished_at ?? summary.created_at)
  }))
)
const reportResultRows = computed<AccountMaintenanceModelResult[]>(
  () => reportDetail.value?.results ?? []
)
const failedModelCount = computed(() => {
  const failed = new Set<string>()
  for (const result of reportResultRows.value) {
    if (result.status !== 'failed') continue
    const model = result.model.trim()
    if (model) failed.add(model)
  }
  return failed.size
})
const overallSummary = computed(() => {
  let accounts = 0
  let models = 0
  let success = 0
  let failure = 0
  let skipped = 0
  for (const item of overallData.value?.items ?? []) {
    const report = item.report
    if (!report) continue
    accounts++
    models += report.model_count
    success += report.success_count
    failure += report.failure_count
    skipped += report.skipped_count
  }
  return { accounts, models, success, failure, skipped }
})
const filteredModels = computed(() => {
  const keyword = modelSearch.value.trim().toLowerCase()
  const entries = modelList.value?.models ?? []
  if (!keyword) return entries
  return entries.filter(
    entry =>
      entry.model.toLowerCase().includes(keyword) ||
      entry.upstream_model.toLowerCase().includes(keyword)
  )
})

const schedulingLabelKeys: Record<SchedulingState, string> = {
  schedulable: 'operationsConsole.accountMaintenanceStatus.schedulable',
  paused: 'operationsConsole.accountMaintenanceStatus.paused',
  rate_limited: 'operationsConsole.accountMaintenanceStatus.rateLimited',
  temp_unschedulable: 'operationsConsole.accountMaintenanceStatus.tempUnschedulable',
  overloaded: 'operationsConsole.accountMaintenanceStatus.overloaded',
  expired: 'operationsConsole.accountMaintenanceStatus.expired',
  error: 'operationsConsole.accountMaintenanceStatus.error',
  inactive: 'operationsConsole.accountMaintenanceStatus.inactive'
}

const runStatusKeys: Record<string, string> = {
  queued: 'operationsConsole.accountMaintenanceRunStatus.queued',
  running: 'operationsConsole.accountMaintenanceRunStatus.running',
  success: 'operationsConsole.accountMaintenanceRunStatus.success',
  partial: 'operationsConsole.accountMaintenanceRunStatus.partial',
  failed: 'operationsConsole.accountMaintenanceRunStatus.failed'
}

const resultStatusKeys: Record<string, string> = {
  success: 'operationsConsole.accountMaintenanceResult.success',
  failed: 'operationsConsole.accountMaintenanceResult.failed',
  skipped: 'operationsConsole.accountMaintenanceResult.skipped'
}

async function load(options: { silent?: boolean } = {}) {
  const request = ++loadVersion
  if (!options.silent) loading.value = true
  loadError.value = ''
  try {
    const data = await accountMaintenanceAPI.list({
      page: page.value,
      page_size: pageSize.value,
      search: appliedQuery.search,
      platform: appliedQuery.platform,
      group_id: appliedQuery.groupId,
      probe_status: appliedQuery.probeStatus
    })
    if (request !== loadVersion) return
    rows.value = data.items ?? []
    total.value = data.total ?? 0
    const visible = new Set(rows.value.map(row => row.id))
    selectedIds.value = selectedIds.value.filter(id => visible.has(id))
  } catch (error) {
    if (request === loadVersion) {
      loadError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceLoadFailed')
      )
    }
  } finally {
    if (request === loadVersion) loading.value = false
  }
}

async function loadGroups() {
  try {
    const result = await adminAPI.groups.getAll()
    groups.value = result.map(group => ({ id: group.id, name: group.name }))
  } catch {
    // The group filter is optional; keep the page usable when it fails.
  }
}

function applyQuery() {
  appliedQuery.search = draftSearch.value.trim()
  appliedQuery.platform = typeof draftPlatform.value === 'string' ? draftPlatform.value : ''
  appliedQuery.groupId =
    typeof draftGroupId.value === 'number' ? draftGroupId.value : Number(draftGroupId.value) || 0
  appliedQuery.probeStatus =
    typeof draftProbeStatus.value === 'string' ? draftProbeStatus.value : ''
  page.value = 1
  selectedIds.value = []
  void load()
}

function resetQuery() {
  draftSearch.value = ''
  draftPlatform.value = ''
  draftGroupId.value = 0
  draftProbeStatus.value = ''
  applyQuery()
}

function handlePageChange(next: number) {
  page.value = next
  selectedIds.value = []
  void load()
}

function handlePageSizeChange(next: number) {
  pageSize.value = next
  page.value = 1
  selectedIds.value = []
  void load()
}

function toggleAll() {
  selectedIds.value = allPageSelected.value ? [] : rows.value.map(row => row.id)
}

function toggleOne(id: number) {
  selectedIds.value = selectedSet.value.has(id)
    ? selectedIds.value.filter(item => item !== id)
    : [...selectedIds.value, id]
}

function isRunActive(status?: string) {
  return status === 'queued' || status === 'running'
}

function rowBusy(row: AccountMaintenanceRow) {
  return isRunActive(row.last_pull_status) || isRunActive(row.last_probe_status)
}

// Priority and schedulable are edited in place through the regular admin account
// APIs, so the table gets the same validation, audit log and scheduler sync as
// the admin account page.
const togglingSchedulable = reactive(new Set<number>())

// The page refreshes itself every few seconds, so a row object captured before a
// request may no longer be the one on screen: apply edits by account id instead.
function patchRow(
  id: number,
  patch: Partial<Pick<AccountMaintenanceRow, 'priority' | 'schedulable'>>
) {
  const current = rows.value.find(item => item.id === id)
  if (current) Object.assign(current, patch)
}

function handlePriorityUpdated(row: AccountMaintenanceRow, updated: Pick<Account, 'priority'>) {
  // The editor already shows the saved value; mirror it onto the row so it stops
  // looking unsaved, then re-read the list so no older in-flight response can
  // put the previous priority back.
  patchRow(row.id, { priority: updated.priority })
  void load({ silent: true })
}

async function handleToggleSchedulable(row: AccountMaintenanceRow) {
  if (togglingSchedulable.has(row.id)) return
  togglingSchedulable.add(row.id)
  const previous = row.schedulable
  // Follow the click at once; the badge next to the switch is derived from this flag.
  patchRow(row.id, { schedulable: !previous })
  try {
    const updated = await adminAPI.accounts.setSchedulable(row.id, !previous)
    patchRow(row.id, { schedulable: updated?.schedulable ?? !previous })
    void load({ silent: true })
  } catch (error) {
    patchRow(row.id, { schedulable: previous })
    app.showError(
      extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceToggleSchedulableFailed')
      )
    )
  } finally {
    togglingSchedulable.delete(row.id)
  }
}

function showInlineError(message: string) {
  app.showError(message)
}

function probeProcessed(row: AccountMaintenanceRow) {
  return row.probe_success_count + row.probe_failure_count + row.probe_skipped_count
}

function probePercent(row: AccountMaintenanceRow): number | null {
  if (row.last_probe_status === 'queued' || row.probe_model_count <= 0) return null
  return Math.min(100, Math.round((probeProcessed(row) / row.probe_model_count) * 100))
}

function probeProgressText(row: AccountMaintenanceRow) {
  const percent = probePercent(row)
  if (percent === null) return t('operationsConsole.accountMaintenanceProbePreparing')
  return `${probeProcessed(row)} / ${row.probe_model_count} · ${percent}%`
}

function runStatusLabel(status?: string) {
  if (!status) return ''
  const key = runStatusKeys[status]
  return key ? t(key) : status
}

function runStatusClass(status?: string) {
  switch (status) {
    case 'success':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800'
    case 'partial':
      return 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-800'
    case 'failed':
      return 'bg-red-50 text-red-700 ring-red-200 dark:bg-red-950/40 dark:text-red-300 dark:ring-red-800'
    case 'running':
      return 'bg-blue-50 text-blue-700 ring-blue-200 dark:bg-blue-950/40 dark:text-blue-300 dark:ring-blue-800'
    case 'queued':
      return 'bg-slate-100 text-slate-600 ring-slate-200 dark:bg-dark-800 dark:text-slate-300 dark:ring-dark-700'
    default:
      return ''
  }
}

function pullButtonLabel(row: AccountMaintenanceRow) {
  if (row.last_pull_status === 'running') return t('operationsConsole.accountMaintenancePulling')
  if (row.last_pull_status === 'queued') return t('operationsConsole.accountMaintenanceRunStatus.queued')
  return t('operationsConsole.accountMaintenancePull')
}

function probeButtonLabel(row: AccountMaintenanceRow) {
  if (row.last_probe_status === 'running') return t('operationsConsole.accountMaintenanceProbing')
  if (row.last_probe_status === 'queued') return t('operationsConsole.accountMaintenanceRunStatus.queued')
  return t('operationsConsole.accountMaintenanceProbe')
}

async function queueAction(
  kind: ActionKind,
  ids: number[],
  options: { autoDeleteFailedModels?: boolean } = {}
) {
  if (actioning.value || ids.length === 0) return
  actioning.value = kind
  try {
    const result =
      kind === 'pull'
        ? await accountMaintenanceAPI.pull(ids)
        : await accountMaintenanceAPI.probe(ids, options.autoDeleteFailedModels ?? false)
    reportQueueResult(kind, ids, result)
    await load({ silent: true })
  } catch (error) {
    app.showError(
      extractApiErrorMessage(error, t('operationsConsole.accountMaintenanceActionFailed'))
    )
  } finally {
    actioning.value = null
  }
}

function reportQueueResult(kind: ActionKind, ids: number[], result: AccountMaintenanceEnqueueResult) {
  if (result.queued > 0) {
    app.showSuccess(
      t(
        kind === 'pull'
          ? 'operationsConsole.accountMaintenancePullQueued'
          : 'operationsConsole.accountMaintenanceProbeQueued',
        { count: result.queued }
      )
    )
  }
  if (result.skipped.length > 0) {
    if (ids.length === 1) {
      app.showWarning(
        t('operationsConsole.accountMaintenanceSkippedOne', {
          reason: result.skipped[0]?.reason ?? ''
        })
      )
    } else {
      app.showWarning(
        t('operationsConsole.accountMaintenanceSkipped', { count: result.skipped.length })
      )
    }
  }
  if (result.queued === 0 && result.skipped.length === 0) {
    app.showInfo(t('operationsConsole.accountMaintenanceNoChanges'))
  }
}

function schedulingState(row: AccountMaintenanceRow): SchedulingState {
  const now = Date.now()
  if (row.status === 'error') return 'error'
  if (row.status === 'inactive') return 'inactive'
  if (row.rate_limit_reset_at && new Date(row.rate_limit_reset_at).getTime() > now) {
    return 'rate_limited'
  }
  if (
    row.temp_unschedulable_until &&
    new Date(row.temp_unschedulable_until).getTime() > now
  ) {
    return 'temp_unschedulable'
  }
  if (row.overload_until && new Date(row.overload_until).getTime() > now) {
    return 'overloaded'
  }
  if (row.expires_at && new Date(row.expires_at).getTime() <= now) return 'expired'
  if (!row.schedulable) return 'paused'
  return 'schedulable'
}

function schedulingStateLabel(state: SchedulingState) {
  return t(schedulingLabelKeys[state])
}

function schedulingStateClass(state: SchedulingState) {
  switch (state) {
    case 'schedulable':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800'
    case 'rate_limited':
    case 'temp_unschedulable':
      return 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-800'
    case 'overloaded':
      return 'bg-violet-50 text-violet-700 ring-violet-200 dark:bg-violet-950/40 dark:text-violet-300 dark:ring-violet-800'
    case 'error':
      return 'bg-red-50 text-red-700 ring-red-200 dark:bg-red-950/40 dark:text-red-300 dark:ring-red-800'
    case 'expired':
    case 'inactive':
    case 'paused':
    default:
      return 'bg-slate-100 text-slate-600 ring-slate-200 dark:bg-dark-800 dark:text-slate-300 dark:ring-dark-700'
  }
}

function schedulingTitle(row: AccountMaintenanceRow) {
  const state = schedulingState(row)
  if (state === 'error') return row.error_message || ''
  if (state === 'rate_limited' && row.rate_limit_reset_at) {
    return t('operationsConsole.accountMaintenanceStatus.rateLimitedUntil', {
      time: formatDateTimeToMinute(row.rate_limit_reset_at)
    })
  }
  if (state === 'temp_unschedulable' && row.temp_unschedulable_until) {
    const reason = row.temp_unschedulable_reason ? ` · ${row.temp_unschedulable_reason}` : ''
    return `${formatDateTimeToMinute(row.temp_unschedulable_until)}${reason}`
  }
  if (state === 'overloaded' && row.overload_until) {
    return formatDateTimeToMinute(row.overload_until)
  }
  if (state === 'expired' && row.expires_at) {
    return formatDateTimeToMinute(row.expires_at)
  }
  return ''
}

function maintenanceTime(value: string | null | undefined) {
  if (!value) return t('operationsConsole.accountMaintenanceNever')
  return formatDateTimeToMinute(value)
}

function maintenanceTimeTitle(value: string | null | undefined) {
  if (!value) return ''
  return formatDateTimeToMinute(value)
}

function groupTitle(row: AccountMaintenanceRow) {
  return row.groups.map(group => group.name).join('、')
}

function resultLabel(status: string) {
  const key = resultStatusKeys[status]
  return key ? t(key) : status
}

function resultClass(status: string) {
  switch (status) {
    case 'success':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800'
    case 'failed':
      return 'bg-red-50 text-red-700 ring-red-200 dark:bg-red-950/40 dark:text-red-300 dark:ring-red-800'
    default:
      return 'bg-slate-100 text-slate-600 ring-slate-200 dark:bg-dark-800 dark:text-slate-300 dark:ring-dark-700'
  }
}

async function openOverallReport() {
  if (reportOpen.value) closeReport()
  if (modelsOpen.value) closeModels()
  overallOpen.value = true
  overallPage.value = 1
  overallOnlyFailed.value = false
  overallData.value = null
  overallError.value = ''
  await loadOverallReport()
}

function closeOverallReport() {
  overallOpen.value = false
  overallVersion++
}

async function loadOverallReport() {
  const version = ++overallVersion
  overallLoading.value = true
  overallError.value = ''
  try {
    const data = await accountMaintenanceAPI.overallReport({
      page: overallPage.value,
      page_size: overallPageSize.value,
      search: appliedQuery.search,
      platform: appliedQuery.platform,
      group_id: appliedQuery.groupId,
      probe_status: appliedQuery.probeStatus
    })
    if (version !== overallVersion) return
    overallData.value = data
  } catch (error) {
    if (version === overallVersion) {
      overallError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceOverallLoadFailed')
      )
    }
  } finally {
    if (version === overallVersion) overallLoading.value = false
  }
}

function handleOverallPageChange(next: number) {
  overallPage.value = next
  void loadOverallReport()
}

function handleOverallPageSizeChange(next: number) {
  overallPageSize.value = next
  overallPage.value = 1
  void loadOverallReport()
}

function overallResults(report: AccountMaintenanceProbeReport | null) {
  if (!report) return []
  return overallOnlyFailed.value
    ? report.results.filter(result => result.status === 'failed')
    : report.results
}

async function openModels(row: AccountMaintenanceRow) {
  if (reportOpen.value) closeReport()
  if (overallOpen.value) closeOverallReport()
  modelsAccount.value = row
  modelsOpen.value = true
  modelList.value = null
  modelsError.value = ''
  modelSearch.value = ''
  await loadModels()
}

async function loadModels() {
  const account = modelsAccount.value
  if (!account) return
  const version = ++modelsVersion
  modelsLoading.value = true
  modelsError.value = ''
  try {
    const result = await accountMaintenanceAPI.models(account.id)
    if (version !== modelsVersion) return
    modelList.value = result
  } catch (error) {
    if (version === modelsVersion) {
      modelsError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceModelsLoadFailed')
      )
    }
  } finally {
    if (version === modelsVersion) modelsLoading.value = false
  }
}

function closeModels() {
  modelsOpen.value = false
  modelsVersion++
}

async function openReport(row: AccountMaintenanceRow) {
  if (modelsOpen.value) closeModels()
  if (overallOpen.value) closeOverallReport()
  reportAccount.value = row
  reportOpen.value = true
  deleteFailedOpen.value = false
  reportSummaries.value = []
  reportActiveId.value = null
  reportDetail.value = null
  reportError.value = ''
  await loadReportSummaries()
}

function closeReport() {
  deleteFailedOpen.value = false
  reportOpen.value = false
  reportVersion++
  reportSelectionVersion++
}

function openDeleteFailedModels() {
  if (failedModelCount.value === 0) return
  deleteFailedOpen.value = true
}

async function confirmDeleteFailedModels() {
  const account = reportAccount.value
  const detail = reportDetail.value
  if (!account || !detail || deleteFailedLoading.value) return
  deleteFailedLoading.value = true
  try {
    const result = await accountMaintenanceAPI.deleteFailedModels(account.id, detail.id)
    deleteFailedOpen.value = false
    if (result.deleted_count > 0) {
      app.showSuccess(
        t('operationsConsole.accountMaintenanceDeleteFailedSuccess', {
          count: result.deleted_count
        })
      )
    } else {
      app.showInfo(t('operationsConsole.accountMaintenanceDeleteFailedNone'))
    }
    await load({ silent: true })
  } catch (error) {
    app.showError(
      extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceDeleteFailedError')
      )
    )
  } finally {
    deleteFailedLoading.value = false
  }
}

async function loadReportSummaries() {
  const account = reportAccount.value
  if (!account) return
  const version = ++reportVersion
  reportSelectionVersion++
  reportLoading.value = true
  reportError.value = ''
  try {
    const list = await accountMaintenanceAPI.reports(account.id)
    if (version !== reportVersion) return
    reportSummaries.value = list
    const preferred = list.find(item => item.id === reportActiveId.value) ?? list[0]
    if (preferred) {
      await selectReport(preferred.id)
    } else {
      reportActiveId.value = null
      reportDetail.value = null
      reportDetailLoading.value = false
    }
  } catch (error) {
    if (version === reportVersion) {
      reportError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceReportLoadFailed')
      )
    }
  } finally {
    if (version === reportVersion) reportLoading.value = false
  }
}

async function selectReport(reportId: number) {
  const account = reportAccount.value
  if (!account) return
  const version = ++reportSelectionVersion
  reportActiveId.value = reportId
  reportDetailLoading.value = true
  reportError.value = ''
  try {
    const detail = await accountMaintenanceAPI.report(account.id, reportId)
    if (version !== reportSelectionVersion) return
    reportDetail.value = detail
  } catch (error) {
    if (version === reportSelectionVersion) {
      reportError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceReportLoadFailed')
      )
    }
  } finally {
    if (version === reportSelectionVersion) reportDetailLoading.value = false
  }
}

async function loadBlacklist() {
  try {
    blacklist.value = normalizeBlacklist(await accountMaintenanceAPI.blacklist())
  } catch {
    // The table is filtered on the server either way; the badge is informational only.
  }
}

async function openBlacklist() {
  if (reportOpen.value) closeReport()
  if (modelsOpen.value) closeModels()
  if (overallOpen.value) closeOverallReport()
  blacklistOpen.value = true
  blacklistOptions.value = null
  await loadBlacklistOptions()
}

async function loadBlacklistOptions() {
  const version = ++blacklistVersion
  blacklistLoading.value = true
  blacklistError.value = ''
  try {
    const [saved, options] = await Promise.all([
      accountMaintenanceAPI.blacklist(),
      accountMaintenanceAPI.blacklistOptions()
    ])
    if (version !== blacklistVersion) return
    blacklist.value = normalizeBlacklist(saved)
    blacklistOptions.value = options
  } catch (error) {
    if (version === blacklistVersion) {
      blacklistError.value = extractApiErrorMessage(
        error,
        t('operationsConsole.accountMaintenanceBlacklistOptionsLoadFailed')
      )
    }
  } finally {
    if (version === blacklistVersion) blacklistLoading.value = false
  }
}

function closeBlacklist() {
  if (blacklistSaving.value) return
  blacklistOpen.value = false
  blacklistVersion++
}

async function saveBlacklist(payload: AccountMaintenanceBlacklist) {
  if (blacklistSaving.value) return
  blacklistSaving.value = true
  try {
    const saved = await accountMaintenanceAPI.updateBlacklist(payload)
    blacklist.value = normalizeBlacklist(saved)
    blacklistOpen.value = false
    app.showSuccess(t('operationsConsole.accountMaintenanceBlacklistSaved'))
    page.value = 1
    selectedIds.value = []
    await load()
  } catch (error) {
    app.showError(
      extractApiErrorMessage(error, t('operationsConsole.accountMaintenanceBlacklistSaveFailed'))
    )
  } finally {
    blacklistSaving.value = false
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || deleteFailedOpen.value) return
  if (overallOpen.value) {
    closeOverallReport()
  } else if (modelsOpen.value) {
    closeModels()
  } else if (reportOpen.value) {
    closeReport()
  }
}

watch([reportOpen, modelsOpen, overallOpen], ([report, models, overall]) => {
  document.body.classList.toggle('overflow-hidden', report || models || overall)
})

onMounted(() => {
  void loadGroups()
  void loadBlacklist()
  void load()
  window.addEventListener('keydown', onKeydown)
  timer = setInterval(() => {
    if (!document.hidden) void load({ silent: true })
  }, 6000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
  window.removeEventListener('keydown', onKeydown)
  document.body.classList.remove('overflow-hidden')
})
</script>

<template>
  <section>
    <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
      <p class="max-w-5xl text-xs leading-5 text-slate-500 dark:text-dark-300">
        {{ t('operationsConsole.accountMaintenanceDescription') }}
      </p>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="account-maintenance-blacklist"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          :title="blacklistTitle"
          @click="openBlacklist"
        >
          <Icon name="ban" size="sm" />
          {{ t('operationsConsole.accountMaintenanceBlacklist') }}
          <span
            v-if="blacklistCount > 0"
            data-testid="account-maintenance-blacklist-count"
            class="rounded-full bg-primary-100 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-primary-700 dark:bg-primary-900/50 dark:text-primary-300"
          >{{ blacklistCount }}</span>
        </button>
        <button
          type="button"
          data-testid="account-maintenance-overall-report"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          @click="openOverallReport"
        >
          <Icon name="document" size="sm" />
          {{ t('operationsConsole.accountMaintenanceOverallReport') }}
        </button>
        <button
          type="button"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          :disabled="loading"
          @click="load()"
        >
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
          {{ loading ? t('operationsConsole.loading') : t('operationsConsole.refresh') }}
        </button>
      </div>
    </div>

    <form
      class="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(0,1fr)_180px_200px_170px_auto] xl:items-end"
      @submit.prevent="applyQuery"
    >
      <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
        <span>{{ t('operationsConsole.accountMaintenanceName') }}</span>
        <SearchInput
          v-model="draftSearch"
          :placeholder="t('operationsConsole.accountMaintenanceSearchPlaceholder')"
          :debounce-ms="0"
        />
      </label>
      <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
        <span>{{ t('operationsConsole.accountMaintenancePlatform') }}</span>
        <Select v-model="draftPlatform" :options="platformOptions" />
      </label>
      <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
        <span>{{ t('operationsConsole.accountMaintenanceGroup') }}</span>
        <Select v-model="draftGroupId" :options="groupOptions" />
      </label>
      <label
        class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300"
        data-testid="account-maintenance-filter-probe-status"
      >
        <span>{{ t('operationsConsole.accountMaintenanceProbeResult') }}</span>
        <Select v-model="draftProbeStatus" :options="probeStatusOptions" />
      </label>
      <div class="flex gap-2 sm:col-span-2 xl:col-span-1">
        <button
          type="submit"
          class="inline-flex h-9 items-center justify-center rounded-lg bg-primary-600 px-4 text-sm font-medium text-white transition-colors hover:bg-primary-700"
        >
          {{ t('operationsConsole.accountMaintenanceQuery') }}
        </button>
        <button
          type="button"
          class="inline-flex h-9 items-center justify-center rounded-lg border border-slate-200 bg-white px-4 text-sm font-medium text-slate-700 transition-colors hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          @click="resetQuery"
        >
          {{ t('operationsConsole.accountMaintenanceReset') }}
        </button>
      </div>
    </form>

    <div
      v-if="selectedCount > 0"
      class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-primary-200 bg-primary-50/60 px-3 py-2 text-sm dark:border-primary-900/60 dark:bg-primary-950/30"
    >
      <span class="font-medium text-primary-700 dark:text-primary-300">
        {{ t('operationsConsole.accountMaintenanceSelected', { count: selectedCount }) }}
      </span>
      <div class="flex flex-wrap gap-2">
        <label
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200"
          :title="t('operationsConsole.accountMaintenanceAutoDeleteFailedHint')"
        >
          <input
            v-model="autoDeleteFailedModels"
            type="checkbox"
            data-testid="account-maintenance-auto-delete"
            class="h-3.5 w-3.5 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
          />
          {{ t('operationsConsole.accountMaintenanceAutoDeleteFailed') }}
        </label>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg bg-primary-600 px-2.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-primary-700 disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="actioning !== null"
          @click="queueAction('pull', selectedIds)"
        >
          <Icon name="refresh" size="xs" />
          {{ t('operationsConsole.accountMaintenanceBatchPull') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg bg-primary-600 px-2.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-primary-700 disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="actioning !== null"
          @click="queueAction('probe', selectedIds, { autoDeleteFailedModels })"
        >
          <Icon name="beaker" size="xs" />
          {{ t('operationsConsole.accountMaintenanceBatchProbe') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          @click="selectedIds = []"
        >
          {{ t('operationsConsole.accountMaintenanceClearSelection') }}
        </button>
      </div>
    </div>

    <div
      v-if="loadError"
      class="mb-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300"
    >
      {{ loadError }}
      <button type="button" class="ml-2 underline" @click="load()">
        {{ t('operationsConsole.retry') }}
      </button>
    </div>

    <div class="overflow-x-auto rounded-2xl bg-white shadow-sm dark:bg-dark-900">
      <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
        <thead class="bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
          <tr>
            <th class="w-10 px-3 py-3 text-left font-medium">
              <input
                type="checkbox"
                class="h-4 w-4 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                :checked="allPageSelected"
                :aria-label="t('operationsConsole.accountMaintenanceSelectAll')"
                @change="toggleAll"
              />
            </th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceName') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceMultiplier') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenancePriority') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceSchedulingStatus') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceGroups') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceLastPull') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceLastProbe') }}</th>
            <th class="whitespace-nowrap px-3 py-3 text-left font-medium">{{ t('operationsConsole.accountMaintenanceActions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
          <tr v-if="loading && rows.length === 0">
            <td colspan="9" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.loading') }}</td>
          </tr>
          <tr v-else-if="rows.length === 0">
            <td colspan="9" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceEmpty') }}</td>
          </tr>
          <tr v-for="row in rows" :key="row.id" data-testid="account-maintenance-row">
            <td class="px-3 py-3">
              <input
                type="checkbox"
                class="h-4 w-4 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                :checked="selectedSet.has(row.id)"
                :aria-label="t('operationsConsole.accountMaintenanceSelectRow', { name: row.name })"
                @change="toggleOne(row.id)"
              />
            </td>
            <td class="px-3 py-3">
              <div class="flex min-w-40 items-center gap-2">
                <PlatformIcon :platform="row.platform" size="sm" class="text-slate-500 dark:text-dark-300" />
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5">
                    <span class="truncate font-medium text-slate-900 dark:text-white">{{ row.name }}</span>
                    <span class="text-xs text-slate-400">#{{ row.id }}</span>
                  </div>
                  <span class="block truncate text-xs text-slate-400">{{ row.type }}</span>
                </div>
              </div>
            </td>
            <td class="px-3 py-3">
              <span
                class="inline-flex min-w-[58px] items-center justify-center rounded-full px-2.5 py-1 text-xs font-semibold tabular-nums ring-1"
                :class="multiplierBadgeClass(row.rate_multiplier)"
              >{{ formatMultiplier(row.rate_multiplier) }}</span>
            </td>
            <td class="px-3 py-3">
              <AccountPriorityCell
                :account="row"
                @updated="handlePriorityUpdated(row, $event)"
                @error="showInlineError"
              />
            </td>
            <td class="px-3 py-3">
              <div class="flex items-center gap-2 whitespace-nowrap">
                <span
                  data-testid="account-maintenance-scheduling-state"
                  class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ring-1"
                  :class="schedulingStateClass(schedulingState(row))"
                  :title="schedulingTitle(row)"
                >{{ schedulingStateLabel(schedulingState(row)) }}</span>
                <button
                  type="button"
                  role="switch"
                  data-testid="account-maintenance-schedulable"
                  class="relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus:ring-offset-dark-800"
                  :class="row.schedulable ? 'bg-primary-500 hover:bg-primary-600' : 'bg-slate-200 hover:bg-slate-300 dark:bg-dark-600 dark:hover:bg-dark-500'"
                  :aria-checked="row.schedulable"
                  :aria-label="t('operationsConsole.accountMaintenanceSchedulingStatus')"
                  :disabled="togglingSchedulable.has(row.id)"
                  :title="row.schedulable ? t('operationsConsole.accountMaintenancePauseScheduling') : t('operationsConsole.accountMaintenanceResumeScheduling')"
                  @click="handleToggleSchedulable(row)"
                >
                  <span
                    aria-hidden="true"
                    class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
                    :class="row.schedulable ? 'translate-x-4' : 'translate-x-0'"
                  ></span>
                </button>
              </div>
            </td>
            <td class="px-3 py-3">
              <div v-if="row.groups.length > 0" class="flex max-w-56 flex-wrap gap-1">
                <span
                  v-for="group in row.groups.slice(0, 3)"
                  :key="group.id"
                  class="inline-flex max-w-full truncate rounded-md bg-slate-100 px-1.5 py-0.5 text-xs text-slate-600 dark:bg-dark-800 dark:text-slate-300"
                >{{ group.name }}</span>
                <span
                  v-if="row.groups.length > 3"
                  class="inline-flex items-center rounded-md bg-slate-100 px-1.5 py-0.5 text-xs text-slate-600 dark:bg-dark-800 dark:text-slate-300"
                  :title="groupTitle(row)"
                >+{{ row.groups.length - 3 }}</span>
              </div>
              <span v-else class="text-xs text-slate-400 dark:text-dark-400">{{ t('operationsConsole.ungrouped') }}</span>
            </td>
            <td class="px-3 py-3">
              <div class="space-y-1 text-xs">
                <div class="flex items-center gap-1.5">
                  <span
                    v-if="isRunActive(row.last_pull_status)"
                    class="inline-block h-1.5 w-1.5 animate-pulse rounded-full bg-blue-500"
                  ></span>
                  <span
                    class="tabular-nums text-slate-600 dark:text-slate-300"
                    :title="maintenanceTimeTitle(row.last_pull_at)"
                  >{{ maintenanceTime(row.last_pull_at) }}</span>
                </div>
                <span
                  v-if="row.last_pull_status"
                  class="inline-flex items-center rounded-full px-1.5 py-0.5 text-[11px] font-medium ring-1"
                  :class="runStatusClass(row.last_pull_status)"
                  :title="row.last_pull_error"
                >{{ runStatusLabel(row.last_pull_status) }}</span>
              </div>
            </td>
            <td class="px-3 py-3">
              <div class="space-y-1 text-xs">
                <div class="flex items-center gap-1.5">
                  <span
                    v-if="isRunActive(row.last_probe_status)"
                    class="inline-block h-1.5 w-1.5 animate-pulse rounded-full bg-blue-500"
                  ></span>
                  <span
                    class="tabular-nums text-slate-600 dark:text-slate-300"
                    :title="maintenanceTimeTitle(row.last_probe_at)"
                  >{{ maintenanceTime(row.last_probe_at) }}</span>
                </div>
                <span
                  v-if="row.last_probe_status"
                  class="inline-flex items-center rounded-full px-1.5 py-0.5 text-[11px] font-medium ring-1"
                  :class="runStatusClass(row.last_probe_status)"
                  :title="row.last_probe_error"
                >{{ runStatusLabel(row.last_probe_status) }}</span>
                <div
                  v-if="isRunActive(row.last_probe_status)"
                  data-testid="account-maintenance-probe-progress"
                  class="mt-1.5 w-32 space-y-1"
                >
                  <div class="h-1.5 overflow-hidden rounded-full bg-slate-200 dark:bg-dark-700">
                    <div
                      v-if="probePercent(row) === null"
                      class="maintenance-progress-indeterminate h-full w-1/3 rounded-full bg-primary-500"
                    ></div>
                    <div
                      v-else
                      class="h-full rounded-full bg-primary-500 transition-[width] duration-500"
                      :style="{ width: `${probePercent(row)}%` }"
                    ></div>
                  </div>
                  <span class="block text-[11px] tabular-nums text-slate-500 dark:text-dark-300">
                    {{ probeProgressText(row) }}
                  </span>
                </div>
              </div>
            </td>
            <td class="px-3 py-3">
              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  data-testid="account-maintenance-pull"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                  :disabled="rowBusy(row) || actioning !== null"
                  @click="queueAction('pull', [row.id])"
                >
                  <Icon name="refresh" size="xs" :class="{ 'animate-spin': row.last_pull_status === 'running' }" />
                  {{ pullButtonLabel(row) }}
                </button>
                <button
                  type="button"
                  data-testid="account-maintenance-probe"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                  :disabled="rowBusy(row) || actioning !== null"
                  @click="queueAction('probe', [row.id])"
                >
                  <Icon name="beaker" size="xs" />
                  {{ probeButtonLabel(row) }}
                </button>
                <button
                  type="button"
                  data-testid="account-maintenance-models"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                  @click="openModels(row)"
                >
                  <Icon name="cube" size="xs" />
                  {{ t('operationsConsole.accountMaintenanceModels') }}
                </button>
                <button
                  type="button"
                  data-testid="account-maintenance-report"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                  :disabled="row.report_count <= 0"
                  @click="openReport(row)"
                >
                  <Icon name="document" size="xs" />
                  {{ t('operationsConsole.accountMaintenanceReport') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <Pagination
      v-if="total > 0"
      class="mt-3"
      :page="page"
      :total="total"
      :page-size="pageSize"
      @update:page="handlePageChange"
      @update:pageSize="handlePageSizeChange"
    />

    <Teleport to="body">
      <div v-if="reportOpen" class="fixed inset-0 z-50">
        <div class="absolute inset-0 bg-slate-900/40 backdrop-blur-[1px]" @click="closeReport"></div>
        <aside class="absolute inset-y-0 right-0 flex w-full max-w-3xl flex-col bg-white shadow-2xl dark:bg-dark-900">
          <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-4 py-3 dark:border-dark-800">
            <div class="min-w-0">
              <h3 class="truncate text-base font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.accountMaintenanceReportTitle', { name: reportAccount?.name ?? '' }) }}
              </h3>
              <p class="mt-0.5 text-xs text-slate-500 dark:text-dark-300">
                {{ t('operationsConsole.accountMaintenanceReportHint') }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                v-if="failedModelCount > 0"
                type="button"
                data-testid="account-maintenance-delete-failed"
                class="inline-flex items-center gap-1 rounded-lg border border-red-200 px-2.5 py-1.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-red-900/60 dark:text-red-300 dark:hover:bg-red-950/30"
                :disabled="deleteFailedLoading"
                @click="openDeleteFailedModels"
              >
                <Icon name="trash" size="xs" />
                {{ t('operationsConsole.accountMaintenanceDeleteFailed') }}
              </button>
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                :disabled="reportLoading"
                @click="loadReportSummaries"
              >
                <Icon name="refresh" size="xs" :class="{ 'animate-spin': reportLoading }" />
                {{ t('operationsConsole.accountMaintenanceReportRefresh') }}
              </button>
              <button
                type="button"
                class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-800 dark:hover:text-slate-200"
                :aria-label="t('operationsConsole.accountMaintenanceReportClose')"
                @click="closeReport"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </header>

          <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3">
            <div v-if="reportError" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300">
              {{ reportError }}
            </div>

            <div v-if="reportOptions.length > 0" class="flex flex-wrap gap-2">
              <button
                v-for="option in reportOptions"
                :key="option.summary.id"
                type="button"
                class="min-w-40 rounded-xl border px-3 py-2 text-left transition-colors"
                :class="option.summary.id === reportActiveId
                  ? 'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-800 dark:bg-primary-950/30 dark:text-primary-300'
                  : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-300 dark:hover:bg-dark-800'"
                @click="selectReport(option.summary.id)"
              >
                <span class="block text-sm font-medium">{{ option.label }}</span>
                <span class="block text-xs opacity-80">{{ option.time }}</span>
              </button>
            </div>

            <div v-if="reportLoading && reportSummaries.length === 0" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.loading') }}
            </div>
            <div v-else-if="!reportLoading && reportSummaries.length === 0" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.accountMaintenanceReportEmpty') }}
            </div>
            <div v-else-if="reportDetailLoading && !reportDetail" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.loading') }}
            </div>

            <template v-else-if="reportDetail">
              <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <div class="rounded-xl border border-slate-200 px-3 py-2 dark:border-dark-800">
                  <span class="block text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceReportTotal') }}</span>
                  <span class="text-lg font-semibold tabular-nums">{{ reportDetail.model_count }}</span>
                </div>
                <div class="rounded-xl border border-emerald-200 px-3 py-2 dark:border-emerald-900/60">
                  <span class="block text-xs text-emerald-600 dark:text-emerald-300">{{ t('operationsConsole.accountMaintenanceResult.success') }}</span>
                  <span class="text-lg font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">{{ reportDetail.success_count }}</span>
                </div>
                <div class="rounded-xl border border-red-200 px-3 py-2 dark:border-red-900/60">
                  <span class="block text-xs text-red-600 dark:text-red-300">{{ t('operationsConsole.accountMaintenanceResult.failed') }}</span>
                  <span class="text-lg font-semibold tabular-nums text-red-700 dark:text-red-300">{{ reportDetail.failure_count }}</span>
                </div>
                <div class="rounded-xl border border-slate-200 px-3 py-2 dark:border-dark-800">
                  <span class="block text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceResult.skipped') }}</span>
                  <span class="text-lg font-semibold tabular-nums">{{ reportDetail.skipped_count }}</span>
                </div>
              </div>

              <div v-if="reportDetail.error_message" class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-700 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-300">
                {{ reportDetail.error_message }}
              </div>

              <div class="overflow-hidden rounded-xl border border-slate-200 dark:border-dark-800">
                <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
                  <thead class="sticky top-0 bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
                    <tr>
                      <th class="px-3 py-2 text-left font-medium">{{ t('operationsConsole.accountMaintenanceReportModel') }}</th>
                      <th class="px-3 py-2 text-left font-medium">{{ t('operationsConsole.accountMaintenanceReportResult') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
                    <tr v-if="reportDetailLoading">
                      <td colspan="2" class="px-3 py-8 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.loading') }}</td>
                    </tr>
                    <tr v-else-if="reportResultRows.length === 0">
                      <td colspan="2" class="px-3 py-8 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceReportNoResults') }}</td>
                    </tr>
                    <tr v-for="result in reportResultRows" :key="result.model">
                      <td class="px-3 py-2">
                        <div class="flex min-w-0 items-center gap-2">
                          <ModelIcon :model="result.model" size="16px" />
                          <span class="break-all font-mono text-xs text-slate-700 dark:text-slate-200">{{ result.model }}</span>
                        </div>
                      </td>
                      <td class="px-3 py-2">
                        <div class="flex flex-wrap items-center gap-2">
                          <span
                            class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ring-1"
                            :class="resultClass(result.status)"
                          >{{ resultLabel(result.status) }}</span>
                          <span v-if="result.latency_ms" class="text-xs tabular-nums text-slate-500 dark:text-dark-300">{{ result.latency_ms }} ms</span>
                        </div>
                        <p
                          v-if="result.error"
                          class="mt-1 max-h-10 overflow-hidden break-all text-xs"
                          :class="result.status === 'failed' ? 'text-red-600 dark:text-red-300' : 'text-slate-500 dark:text-dark-300'"
                          :title="result.error"
                        >{{ result.error }}</p>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </template>
          </div>
        </aside>
      </div>
    </Teleport>

    <ConfirmDialog
      v-if="reportOpen"
      :show="deleteFailedOpen"
      :title="t('operationsConsole.accountMaintenanceDeleteFailedTitle')"
      :message="t('operationsConsole.accountMaintenanceDeleteFailedConfirmMessage', { count: failedModelCount })"
      :confirm-text="t('operationsConsole.accountMaintenanceDeleteFailedConfirmAction')"
      :cancel-text="t('common.cancel')"
      danger
      @confirm="confirmDeleteFailedModels"
      @cancel="deleteFailedOpen = false"
    />

    <Teleport to="body">
      <div v-if="modelsOpen" class="fixed inset-0 z-50">
        <div class="absolute inset-0 bg-slate-900/40 backdrop-blur-[1px]" @click="closeModels"></div>
        <aside
          data-testid="account-maintenance-models-drawer"
          class="absolute inset-y-0 right-0 flex w-full max-w-2xl flex-col bg-white shadow-2xl dark:bg-dark-900"
        >
          <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-4 py-3 dark:border-dark-800">
            <div class="min-w-0">
              <h3 class="truncate text-base font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.accountMaintenanceModelsTitle', { name: modelsAccount?.name ?? '' }) }}
              </h3>
              <p class="mt-0.5 text-xs text-slate-500 dark:text-dark-300">
                {{ modelList
                  ? t('operationsConsole.accountMaintenanceModelsCount', { count: modelList.count })
                  : t('operationsConsole.accountMaintenanceModelsHint') }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                :disabled="modelsLoading"
                @click="loadModels"
              >
                <Icon name="refresh" size="xs" :class="{ 'animate-spin': modelsLoading }" />
                {{ t('operationsConsole.refresh') }}
              </button>
              <button
                type="button"
                class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-800 dark:hover:text-slate-200"
                :aria-label="t('operationsConsole.accountMaintenanceModelsClose')"
                @click="closeModels"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </header>

          <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3">
            <div v-if="modelsError" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300">
              {{ modelsError }}
            </div>

            <SearchInput
              v-if="modelList && modelList.count > 0"
              v-model="modelSearch"
              :placeholder="t('operationsConsole.accountMaintenanceModelsSearchPlaceholder')"
              :debounce-ms="0"
            />

            <div v-if="modelsLoading && !modelList" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.loading') }}
            </div>
            <div v-else-if="modelList && modelList.count === 0" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.accountMaintenanceModelsEmpty') }}
            </div>
            <div v-else-if="modelList && filteredModels.length === 0" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.accountMaintenanceModelsNoMatch') }}
            </div>
            <div v-else-if="modelList" class="overflow-hidden rounded-xl border border-slate-200 dark:border-dark-800">
              <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
                <thead class="sticky top-0 bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
                  <tr>
                    <th class="px-3 py-2 text-left font-medium">{{ t('operationsConsole.accountMaintenanceModelsModel') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
                  <tr v-for="entry in filteredModels" :key="entry.model">
                    <td class="px-3 py-2">
                      <div class="flex min-w-0 flex-wrap items-center gap-2">
                        <ModelIcon :model="entry.upstream_model" size="16px" />
                        <span class="break-all font-mono text-xs text-slate-700 dark:text-slate-200">{{ entry.model }}</span>
                        <span
                          v-if="entry.custom"
                          class="inline-flex items-center rounded-full bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-800"
                        >{{ t('operationsConsole.accountMaintenanceModelsCustom') }}</span>
                      </div>
                      <p v-if="entry.custom" class="mt-1 break-all font-mono text-xs text-slate-500 dark:text-dark-300">
                        → {{ entry.upstream_model }}
                      </p>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </aside>
      </div>
    </Teleport>

    <Teleport to="body">
      <div v-if="overallOpen" class="fixed inset-0 z-50">
        <div class="absolute inset-0 bg-slate-900/40 backdrop-blur-[1px]" @click="closeOverallReport"></div>
        <aside
          data-testid="account-maintenance-overall-drawer"
          class="overall-report-drawer absolute inset-y-0 left-0 flex w-full flex-col bg-white shadow-2xl dark:bg-dark-900 md:w-1/2"
        >
          <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-4 py-3 dark:border-dark-800">
            <div class="min-w-0">
              <h3 class="truncate text-base font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.accountMaintenanceOverallTitle') }}
              </h3>
              <p class="mt-0.5 text-xs text-slate-500 dark:text-dark-300">
                {{ t('operationsConsole.accountMaintenanceOverallHint') }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:text-slate-300 dark:hover:bg-dark-800"
                :disabled="overallLoading"
                @click="loadOverallReport"
              >
                <Icon name="refresh" size="xs" :class="{ 'animate-spin': overallLoading }" />
                {{ t('operationsConsole.refresh') }}
              </button>
              <button
                type="button"
                class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-800 dark:hover:text-slate-200"
                :aria-label="t('operationsConsole.accountMaintenanceOverallClose')"
                @click="closeOverallReport"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </header>

          <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3">
            <div v-if="overallError" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300">
              {{ overallError }}
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs text-slate-500 dark:text-dark-300">
                {{ overallData
                  ? t('operationsConsole.accountMaintenanceOverallPageAccounts', { count: overallData.items.length })
                  : '' }}
              </span>
              <label class="inline-flex items-center gap-1.5 text-xs text-slate-600 dark:text-dark-300">
                <input
                  v-model="overallOnlyFailed"
                  type="checkbox"
                  data-testid="account-maintenance-overall-only-failed"
                  class="h-3.5 w-3.5 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                />
                {{ t('operationsConsole.accountMaintenanceOverallOnlyFailed') }}
              </label>
            </div>

            <div v-if="overallLoading && !overallData" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.loading') }}
            </div>
            <div v-else-if="overallData && overallData.items.length === 0" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.accountMaintenanceOverallEmpty') }}
            </div>

            <template v-else-if="overallData">
              <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
                <div class="rounded-xl border border-slate-200 px-3 py-2 dark:border-dark-800">
                  <span class="block text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceOverallAccounts') }}</span>
                  <span class="text-lg font-semibold tabular-nums">{{ overallSummary.accounts }}</span>
                </div>
                <div class="rounded-xl border border-slate-200 px-3 py-2 dark:border-dark-800">
                  <span class="block text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceReportTotal') }}</span>
                  <span class="text-lg font-semibold tabular-nums">{{ overallSummary.models }}</span>
                </div>
                <div class="rounded-xl border border-emerald-200 px-3 py-2 dark:border-emerald-900/60">
                  <span class="block text-xs text-emerald-600 dark:text-emerald-300">{{ t('operationsConsole.accountMaintenanceResult.success') }}</span>
                  <span class="text-lg font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">{{ overallSummary.success }}</span>
                </div>
                <div class="rounded-xl border border-red-200 px-3 py-2 dark:border-red-900/60">
                  <span class="block text-xs text-red-600 dark:text-red-300">{{ t('operationsConsole.accountMaintenanceResult.failed') }}</span>
                  <span class="text-lg font-semibold tabular-nums text-red-700 dark:text-red-300">{{ overallSummary.failure }}</span>
                </div>
                <div class="rounded-xl border border-slate-200 px-3 py-2 dark:border-dark-800">
                  <span class="block text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.accountMaintenanceResult.skipped') }}</span>
                  <span class="text-lg font-semibold tabular-nums">{{ overallSummary.skipped }}</span>
                </div>
              </div>

              <div
                v-for="item in overallData.items"
                :key="item.account_id"
                class="overflow-hidden rounded-xl border border-slate-200 dark:border-dark-800"
              >
                <header class="flex flex-wrap items-center justify-between gap-2 bg-slate-50 px-3 py-2 dark:bg-dark-950">
                  <div class="flex min-w-0 items-center gap-2">
                    <PlatformIcon :platform="item.platform" size="sm" class="text-slate-500 dark:text-dark-300" />
                    <span class="truncate text-sm font-medium text-slate-900 dark:text-white">{{ item.account_name }}</span>
                    <span class="text-xs text-slate-400">#{{ item.account_id }}</span>
                  </div>
                  <div v-if="item.report" class="flex flex-wrap items-center gap-2 text-xs">
                    <span
                      class="inline-flex items-center rounded-full px-1.5 py-0.5 text-[11px] font-medium ring-1"
                      :class="runStatusClass(item.report.status)"
                    >{{ runStatusLabel(item.report.status) }}</span>
                    <span class="tabular-nums text-slate-500 dark:text-dark-300">
                      {{ formatDateTimeToMinute(item.report.finished_at ?? item.report.created_at) }}
                    </span>
                  </div>
                  <span v-else class="text-xs text-slate-400 dark:text-dark-400">
                    {{ t('operationsConsole.accountMaintenanceOverallNoReport') }}
                  </span>
                </header>

                <template v-if="item.report">
                  <div class="flex flex-wrap gap-x-3 gap-y-1 px-3 pt-2 text-xs text-slate-500 dark:text-dark-300">
                    <span>{{ t('operationsConsole.accountMaintenanceReportTotal') }}: <b class="tabular-nums">{{ item.report.model_count }}</b></span>
                    <span class="text-emerald-600 dark:text-emerald-300">{{ t('operationsConsole.accountMaintenanceResult.success') }}: {{ item.report.success_count }}</span>
                    <span class="text-red-600 dark:text-red-300">{{ t('operationsConsole.accountMaintenanceResult.failed') }}: {{ item.report.failure_count }}</span>
                    <span>{{ t('operationsConsole.accountMaintenanceResult.skipped') }}: {{ item.report.skipped_count }}</span>
                  </div>
                  <p
                    v-if="item.report.error_message"
                    class="mx-3 mt-1 truncate text-xs text-amber-600 dark:text-amber-300"
                    :title="item.report.error_message"
                  >{{ item.report.error_message }}</p>
                  <div class="p-3">
                    <div class="overflow-hidden rounded-lg border border-slate-200 dark:border-dark-800">
                      <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
                        <thead class="bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
                          <tr>
                            <th class="px-3 py-2 text-left font-medium">{{ t('operationsConsole.accountMaintenanceReportModel') }}</th>
                            <th class="px-3 py-2 text-left font-medium">{{ t('operationsConsole.accountMaintenanceReportResult') }}</th>
                          </tr>
                        </thead>
                        <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
                          <tr v-if="overallResults(item.report).length === 0">
                            <td colspan="2" class="px-3 py-6 text-center text-xs text-slate-500 dark:text-dark-300">
                              {{ overallOnlyFailed
                                ? t('operationsConsole.accountMaintenanceOverallNoFailed')
                                : t('operationsConsole.accountMaintenanceReportNoResults') }}
                            </td>
                          </tr>
                          <tr v-for="result in overallResults(item.report)" :key="result.model">
                            <td class="px-3 py-2">
                              <div class="flex min-w-0 items-center gap-2">
                                <ModelIcon :model="result.model" size="16px" />
                                <span class="break-all font-mono text-xs text-slate-700 dark:text-slate-200">{{ result.model }}</span>
                              </div>
                            </td>
                            <td class="px-3 py-2">
                              <div class="flex flex-wrap items-center gap-2">
                                <span
                                  class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ring-1"
                                  :class="resultClass(result.status)"
                                >{{ resultLabel(result.status) }}</span>
                                <span v-if="result.latency_ms" class="text-xs tabular-nums text-slate-500 dark:text-dark-300">{{ result.latency_ms }} ms</span>
                              </div>
                              <p
                                v-if="result.error"
                                class="mt-1 max-h-10 overflow-hidden break-all text-xs"
                                :class="result.status === 'failed' ? 'text-red-600 dark:text-red-300' : 'text-slate-500 dark:text-dark-300'"
                                :title="result.error"
                              >{{ result.error }}</p>
                            </td>
                          </tr>
                        </tbody>
                      </table>
                    </div>
                  </div>
                </template>
              </div>
            </template>
          </div>

          <footer v-if="overallData && overallData.total > 0" class="border-t border-slate-200 px-4 py-3 dark:border-dark-800">
            <Pagination
              :page="overallPage"
              :total="overallData.total"
              :page-size="overallPageSize"
              @update:page="handleOverallPageChange"
              @update:pageSize="handleOverallPageSizeChange"
            />
          </footer>
        </aside>
      </div>
    </Teleport>

    <AccountMaintenanceBlacklistDialog
      :show="blacklistOpen"
      :blacklist="blacklist"
      :options="blacklistOptions"
      :loading="blacklistLoading"
      :error="blacklistError"
      :saving="blacklistSaving"
      @close="closeBlacklist"
      @retry="loadBlacklistOptions"
      @save="saveBlacklist"
    />
  </section>
</template>

<style scoped>
@keyframes maintenance-progress-indeterminate {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(350%);
  }
}

.maintenance-progress-indeterminate {
  animation: maintenance-progress-indeterminate 1.2s ease-in-out infinite;
}

@keyframes overall-report-drawer-in {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(0);
  }
}

.overall-report-drawer {
  animation: overall-report-drawer-in 0.2s ease-out;
}
</style>
