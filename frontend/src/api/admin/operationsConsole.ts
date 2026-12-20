import { apiClient } from '../client'
import type { GroupPlatform, PaginatedResponse } from '@/types'

export interface OperationsGroup { id: number; name: string }
export interface OperationsWallGroup extends OperationsGroup { accounts: OperationsAccount[] }
export interface OperationsWallGroups { current: OperationsWallGroup[]; past: OperationsWallGroup[] }
export interface OperationsGroupCleanup { removed: number; detached: number; failed: number }
export interface OperationsAccount { id: number; name: string; priority?: number; platform: string; protocol: string; groups: OperationsGroup[]; has_ungrouped?: boolean; detect_paused?: boolean }
export interface AccountChoice { account_id: number; model_id: string }
export interface OperationsTask {
  id: number; name: string; enabled: boolean; interval_hours: number; account_configs: AccountChoice[]
  reasoning_effort: string; prompt: string; storage_source: string; config_version: number
  last_triggered_at: string | null; next_run_at: string | null; progress?: Record<string, number>
}
export interface OperationsResult {
  id: number; task_id: number; run_id: string; account_id: number; task_name: string; account_name: string
  groups: OperationsGroup[]; model_id: string; upstream_model_id: string; reasoning_effort: string
  effective_reasoning?: Record<string, unknown>; status: string; error_message?: string; error_code?: string
  active_round?: boolean
  created_at: string; finished_at: string | null; queued_at: string; expires_at: string
  ttft_ms: number | null; first_text_ms: number | null; tps: number | null
  input_tokens: number | null; output_tokens: number | null; reasoning_tokens: number | null
  upstream_duration_ms: number | null; object_key?: string
}
export interface OperationsStatus { running: number; queued: number; cleanup_failed: number; max_workers: number }
export interface StorageSource { id: string; available: boolean; endpoint: string; bucket: string; prefix: string; error?: string }
export interface ModelCatalog { models: string[]; source: string; queried_at: string; metadata: Record<string, { supported_reasoning_levels?: string[]; reasoning?: boolean }> }
export interface ResultQuery { view: 'latest' | 'history'; scope?: 'current' | 'past'; group_by?: 'account'; group_id?: number; account_id?: number; task_id?: number; status?: string; before_id?: number; before_account_id?: number; limit?: number; from?: string; to?: string }
export interface ResultPage { items: OperationsResult[]; has_more: boolean; next_id: number; next_account_id?: number; account_has_more?: Record<number, boolean> }
/** cache_hit_rate and the token counts are real cumulative values; setting.floor is the minimum rate the public snapshot may disclose (null = unset). */
export interface GroupCacheSetting { enabled: boolean; floor: number | null }
/** Query conditions of the operations console list; an empty string means "any". */
export interface GroupCacheQuery { search: string; platform: string; status: string }
/** items is always an array, also when nothing matches the query. */
export interface GroupCachePage { items: GroupCacheRow[] }
export interface GroupCacheRow {
  group_id: number; name: string; platform: GroupPlatform; rate_multiplier: number; model_count: number
  monitor?: { status: string; model: string }; cache_hit_rate: number
  input_tokens: number; cache_creation_tokens: number; cache_read_tokens: number
  setting: GroupCacheSetting
}
export interface AffiliateRebateConversionRule {
  user_id: number
  email?: string
  username?: string
  enabled: boolean
  conversion_percent: number
  probability_percent: number
  threshold_amount: number
  rebate_rate_percent: number
  created_at: string
  updated_at: string
}
export interface AffiliateRebateConversionRuleInput {
  enabled: boolean
  conversion_percent: number
  probability_percent: number
  threshold_amount: number
}
export interface AffiliateRebateConversionRuleQuery {
  page?: number
  page_size?: number
  search?: string
}
export interface AffiliateRebateUserSummary { id: number; email: string; username: string }
export type AffiliateRebateConversionSource = 'payment_order' | 'redeem_code' | 'admin_balance'
export interface AffiliateRebateConversionLog {
  id: number
  ledger_id: number
  inviter_user_id: number
  inviter_email: string
  inviter_username: string
  invitee_user_id: number | null
  invitee_email: string
  invitee_username: string
  source_type: AffiliateRebateConversionSource
  source_order_id: number | null
  source_ref_id: number | null
  original_base_amount: number
  converted_base_amount: number
  conversion_percent: number
  probability_percent: number
  rebate_rate_percent: number
  rebate_amount: number
  created_at: string
}
export interface AffiliateRebateConversionLogQuery {
  page?: number
  page_size?: number
  search?: string
  inviter_user_id?: number
  source_type?: string
  start_at?: string
  end_at?: string
  timezone?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}
export interface AffiliateRebateSimulationInput {
  user_id?: number
  conversion_percent: number
  probability_percent: number
  threshold_amount: number
  count: number
}
export type AffiliateRebateSimulationStatus = 'below_threshold' | 'probability_missed' | 'converted' | 'converted_to_zero'
export type AffiliateRebateSimulationVerdict = 'normal' | 'high' | 'low' | 'insufficient_sample'
export interface AffiliateRebateSimulationItem {
  index: number
  recharge_amount: number
  conversion_eligible: boolean
  converted: boolean
  status: AffiliateRebateSimulationStatus
  converted_base_amount: number
  reduction_amount: number
  conversion_percent: number
  probability_percent: number
  rebate_rate_percent: number
  rebate_amount: number
}
export interface AffiliateRebateSimulationSummary {
  count: number
  eligible_count: number
  below_threshold_count: number
  converted_count: number
  probability_missed_count: number
  zero_base_count: number
  original_base_total: number
  converted_base_total: number
  reduction_total: number
  reduction_rate: number
  average_recharge_amount: number
  actual_conversion_rate: number
  overall_conversion_rate: number
  configured_conversion_percent: number
  configured_probability_percent: number
  probability_deviation_percent: number
  threshold_amount: number
  rebate_rate_percent: number
  rebate_amount_total: number
}
export interface AffiliateRebateSimulationReport {
  sample_sufficient: boolean
  verdict: AffiliateRebateSimulationVerdict
  deviation_percent: number
  tolerance_percent: number
}
export interface AffiliateRebateSimulationResult {
  user_id?: number
  items: AffiliateRebateSimulationItem[]
  summary: AffiliateRebateSimulationSummary
  report: AffiliateRebateSimulationReport
}
const base = '/admin/operations'
export const operationsApi = {
  async accounts() { return (await apiClient.get<OperationsAccount[]>(`${base}/accounts`)).data },
  async models(id: number, refresh = false) { return (await apiClient.get<ModelCatalog>(`${base}/accounts/${id}/models`, { params: { refresh }, timeout: 25000 })).data },
  async storage() { return (await apiClient.get<StorageSource[]>(`${base}/storage-sources`)).data },
  async testStorage(source: string) { return (await apiClient.post(`${base}/storage-sources/${source}/test`, {}, { timeout: 35000 })).data },
  async tasks() { return (await apiClient.get<OperationsTask[]>(`${base}/tasks`)).data },
  async save(task: OperationsTask) {
    const config = { timeout: 180000 }
    return (task.id ? await apiClient.put<OperationsTask>(`${base}/tasks/${task.id}`, task, config) : await apiClient.post<OperationsTask>(`${base}/tasks`, task, config)).data
  },
  async enable(task: OperationsTask) { return (await apiClient.put<OperationsTask>(`${base}/tasks/${task.id}/enabled`, { enabled: !task.enabled, config_version: task.config_version })).data },
  async setDetectPaused(id: number, paused: boolean) { return (await apiClient.put<OperationsAccount>(`${base}/accounts/${id}/detection`, { paused })).data },
  async remove(id: number) { return (await apiClient.delete(`${base}/tasks/${id}`)).data },
  async trigger(id: number, requestId: string) { return (await apiClient.post<{ run_id: string; queued: number; existing: boolean }>(`${base}/tasks/${id}/runs`, { request_id: requestId })).data },
  async results(params: ResultQuery, signal?: AbortSignal) { return (await apiClient.get<ResultPage>(`${base}/results`, { params, signal })).data },
  async filters() { return (await apiClient.get<OperationsAccount[]>(`${base}/results/filters`)).data },
  async groups() { return (await apiClient.get<OperationsWallGroups>(`${base}/results/groups`)).data },
  async cleanGroup(id: number) { return (await apiClient.delete<OperationsGroupCleanup>(`${base}/results/groups/${id}`, { timeout: 180000 })).data },
  async cleanAccount(id: number, groupID?: number) { return (await apiClient.delete<OperationsGroupCleanup>(`${base}/results/accounts/${id}`, { params: { group_id: groupID }, timeout: 180000 })).data },
  async content(id: number) { return (await apiClient.get<{ html: string }>(`${base}/results/${id}/content`)).data.html },
  async status() { return (await apiClient.get<OperationsStatus>(`${base}/status`)).data },
  async run(id: string) { return (await apiClient.get<OperationsResult[]>(`${base}/runs/${id}`)).data },
  async groupCache(query: GroupCacheQuery) { return (await apiClient.get<GroupCachePage>(`${base}/group-cache`, { params: query })).data },
  async updateGroupCache(id: number, setting: GroupCacheSetting) { return (await apiClient.put<GroupCacheSetting>(`${base}/group-cache/${id}`, setting)).data },
  async lookupAffiliateRebateUsers(q: string) { return (await apiClient.get<AffiliateRebateUserSummary[]>(`${base}/affiliate-rebate/users/lookup`, { params: { q } })).data },
  async affiliateRebateRules(query: AffiliateRebateConversionRuleQuery = {}) {
    return (await apiClient.get<PaginatedResponse<AffiliateRebateConversionRule>>(`${base}/affiliate-rebate/rules`, {
      params: { page: query.page ?? 1, page_size: query.page_size ?? 20, search: query.search ?? '' },
    })).data
  },
  async saveAffiliateRebateRule(userID: number, input: AffiliateRebateConversionRuleInput) {
    return (await apiClient.put<AffiliateRebateConversionRule>(`${base}/affiliate-rebate/rules/${userID}`, input)).data
  },
  async deleteAffiliateRebateRule(userID: number) {
    return (await apiClient.delete<{ user_id: number }>(`${base}/affiliate-rebate/rules/${userID}`)).data
  },
  async simulateAffiliateRebate(input: AffiliateRebateSimulationInput) {
    return (await apiClient.post<AffiliateRebateSimulationResult>(`${base}/affiliate-rebate/simulate`, input)).data
  },
  async affiliateRebateLogs(query: AffiliateRebateConversionLogQuery = {}) {
    const params: Record<string, unknown> = {
      page: query.page ?? 1,
      page_size: query.page_size ?? 20,
    }
    if (query.search) params.search = query.search
    if (query.inviter_user_id) params.inviter_user_id = query.inviter_user_id
    if (query.source_type) params.source_type = query.source_type
    if (query.start_at) params.start_at = query.start_at
    if (query.end_at) params.end_at = query.end_at
    if (query.timezone) params.timezone = query.timezone
    if (query.sort_by) params.sort_by = query.sort_by
    if (query.sort_order) params.sort_order = query.sort_order
    return (await apiClient.get<PaginatedResponse<AffiliateRebateConversionLog>>(`${base}/affiliate-rebate/logs`, { params })).data
  }
}
