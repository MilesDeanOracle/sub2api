import { apiClient } from '../client'

export interface AccountMaintenanceGroup {
  id: number
  name: string
  platform?: string
}

export interface AccountMaintenanceRow {
  id: number
  name: string
  platform: string
  type: string
  rate_multiplier: number
  // Lower is scheduled earlier; edited in place through the account update API.
  priority: number
  status: string
  schedulable: boolean
  error_message?: string
  rate_limit_reset_at: string | null
  temp_unschedulable_until: string | null
  temp_unschedulable_reason?: string
  overload_until: string | null
  expires_at: string | null
  groups: AccountMaintenanceGroup[]
  last_pull_at: string | null
  last_pull_status?: string
  last_pull_error?: string
  last_probe_at: string | null
  last_probe_status?: string
  last_probe_error?: string
  probe_model_count: number
  probe_success_count: number
  probe_failure_count: number
  probe_skipped_count: number
  report_count: number
}

export interface AccountMaintenancePage {
  items: AccountMaintenanceRow[]
  total: number
  page: number
  page_size: number
}

export interface AccountMaintenanceQuery {
  page: number
  page_size: number
  search?: string
  platform?: string
  group_id?: number
  // Status of the account's most recent probe run: 'success' | 'partial' | 'failed'.
  // Omitted or empty means every account, including those never probed.
  probe_status?: string
}

export interface AccountMaintenanceEnqueueSkip {
  account_id: number
  reason: string
}

export interface AccountMaintenanceEnqueueResult {
  queued: number
  skipped: AccountMaintenanceEnqueueSkip[]
}

export type AccountMaintenanceRunStatus = 'queued' | 'running' | 'success' | 'partial' | 'failed'

export interface AccountMaintenanceProbeReportSummary {
  id: number
  account_id: number
  status: AccountMaintenanceRunStatus
  model_count: number
  success_count: number
  failure_count: number
  skipped_count: number
  error_message?: string
  started_at: string | null
  finished_at: string | null
  created_at: string
}

export interface AccountMaintenanceModelResult {
  model: string
  status: 'success' | 'failed' | 'skipped'
  latency_ms?: number
  error?: string
}

export interface AccountMaintenanceProbeReport extends AccountMaintenanceProbeReportSummary {
  results: AccountMaintenanceModelResult[]
}

export interface AccountMaintenanceModelEntry {
  model: string
  upstream_model: string
  custom: boolean
}

export interface AccountMaintenanceModelList {
  account_id: number
  account_name: string
  count: number
  models: AccountMaintenanceModelEntry[]
}

export interface AccountMaintenanceDeleteFailedModelsResult {
  deleted_count: number
  missing_count: number
  remaining_count: number
  models: string[]
}

export interface AccountMaintenanceOverallReportItem {
  account_id: number
  account_name: string
  platform: string
  report: AccountMaintenanceProbeReport | null
}

export interface AccountMaintenanceOverallReportPage {
  items: AccountMaintenanceOverallReportItem[]
  total: number
  page: number
  page_size: number
}

// Blacklisted accounts, plus every account of a blacklisted group, are hidden
// from the maintenance table and the overall report.
export interface AccountMaintenanceBlacklist {
  group_ids: number[]
  account_ids: number[]
}

export interface AccountMaintenanceBlacklistAccount {
  id: number
  name: string
  platform: string
}

export interface AccountMaintenanceBlacklistGroup {
  id: number
  name: string
  platform?: string
  accounts: AccountMaintenanceBlacklistAccount[]
}

export interface AccountMaintenanceBlacklistOptions {
  groups: AccountMaintenanceBlacklistGroup[]
  ungrouped_accounts: AccountMaintenanceBlacklistAccount[]
}

const base = '/admin/account-maintenance'

export async function list(
  params: AccountMaintenanceQuery,
  signal?: AbortSignal
): Promise<AccountMaintenancePage> {
  const { data } = await apiClient.get<AccountMaintenancePage>(base, { params, signal })
  return data
}

export async function overallReport(
  params: AccountMaintenanceQuery
): Promise<AccountMaintenanceOverallReportPage> {
  const { data } = await apiClient.get<AccountMaintenanceOverallReportPage>(
    `${base}/overall-report`,
    { params }
  )
  return data
}

export async function pull(accountIds: number[]): Promise<AccountMaintenanceEnqueueResult> {
  const { data } = await apiClient.post<AccountMaintenanceEnqueueResult>(`${base}/pull`, {
    account_ids: accountIds
  })
  return data
}

export async function probe(
  accountIds: number[],
  autoDeleteFailedModels = false
): Promise<AccountMaintenanceEnqueueResult> {
  const { data } = await apiClient.post<AccountMaintenanceEnqueueResult>(`${base}/probe`, {
    account_ids: accountIds,
    auto_delete_failed_models: autoDeleteFailedModels
  })
  return data
}

export async function models(accountId: number): Promise<AccountMaintenanceModelList> {
  const { data } = await apiClient.get<AccountMaintenanceModelList>(
    `${base}/${accountId}/models`
  )
  return data
}

export async function reports(accountId: number): Promise<AccountMaintenanceProbeReportSummary[]> {
  const { data } = await apiClient.get<AccountMaintenanceProbeReportSummary[]>(
    `${base}/${accountId}/reports`
  )
  return data ?? []
}

export async function report(
  accountId: number,
  reportId: number
): Promise<AccountMaintenanceProbeReport> {
  const { data } = await apiClient.get<AccountMaintenanceProbeReport>(
    `${base}/${accountId}/reports/${reportId}`
  )
  return data
}

export async function deleteFailedModels(
  accountId: number,
  reportId: number
): Promise<AccountMaintenanceDeleteFailedModelsResult> {
  const { data } = await apiClient.post<AccountMaintenanceDeleteFailedModelsResult>(
    `${base}/${accountId}/reports/${reportId}/delete-failed-models`
  )
  return data
}

export async function blacklist(): Promise<AccountMaintenanceBlacklist> {
  const { data } = await apiClient.get<AccountMaintenanceBlacklist>(`${base}/blacklist`)
  return data
}

// Replaces the whole blacklist; both lists must be sent and an empty list clears it.
export async function updateBlacklist(
  payload: AccountMaintenanceBlacklist
): Promise<AccountMaintenanceBlacklist> {
  const { data } = await apiClient.put<AccountMaintenanceBlacklist>(`${base}/blacklist`, payload)
  return data
}

export async function blacklistOptions(): Promise<AccountMaintenanceBlacklistOptions> {
  const { data } = await apiClient.get<AccountMaintenanceBlacklistOptions>(
    `${base}/blacklist/options`
  )
  return data
}

export const accountMaintenanceAPI = {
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

export default accountMaintenanceAPI
