import { apiClient } from '../client'

export interface IqTestModelPoolItem {
  model: string
  reasoning_effort: string
}

export interface IqTestGroupView {
  id: number
  name: string
  platform: string
  status: string
  is_exclusive: boolean
}

export interface IqTestApiKeyView {
  id: number
  name: string
  masked: string
  user_id: number
  user_email: string
  status: string
  group_id: number
}

export interface IqTestLatestRun {
  id: number
  status: string
  finished_at: string | null
  model: string
  duration_ms: number | null
}

export interface IqTestTarget {
  id: number
  group: IqTestGroupView
  display_name: string
  sort_order: number
  enabled: boolean
  is_public: boolean
  api_key: IqTestApiKeyView
  protocol: string
  model_pool: IqTestModelPoolItem[]
  rotation: string
  interval_minutes: number
  jitter_seconds: number
  active_start_hour: number | null
  active_end_hour: number | null
  traffic_gate_minutes: number
  pinned_run_id: number | null
  next_run_at: string | null
  last_skip_reason: string
  last_skip_at: string | null
  version: number
  health: string
  latest_run: IqTestLatestRun | null
  public_run_count: number
}

export interface IqTestTargetInput {
  group_id: number
  display_name: string
  sort_order: number
  enabled: boolean
  is_public: boolean
  api_key_id: number
  protocol: string
  model_pool: IqTestModelPoolItem[]
  rotation: string
  interval_minutes: number
  jitter_seconds: number
  active_start_hour: number | null
  active_end_hour: number | null
  traffic_gate_minutes: number
  version: number
}

export interface IqTestRun {
  id: number
  target_id: number
  group_name: string
  account_id: number | null
  account_name: string
  account_degraded: boolean
  trigger_type: string
  triggered_by: number
  status: string
  protocol: string
  model: string
  reasoning_effort: string
  actual_prompt: string
  prompt_version: number
  queued_at: string
  started_at: string | null
  finished_at: string | null
  first_text_ms: number | null
  first_reasoning_ms: number | null
  ttft_ms: number | null
  duration_ms: number | null
  input_tokens: number | null
  output_tokens: number | null
  reasoning_tokens: number | null
  tps: number | null
  html_bytes: number | null
  error_code: string
  error_message: string
  hidden: boolean
  pinned: boolean
}

export interface IqTestPaginatedRuns {
  items: IqTestRun[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface IqTestConfig {
  feature_enabled: boolean
  visibility: 'all' | 'admin'
  scheduler_enabled: boolean
  max_concurrency: number
  run_timeout_seconds: number
  max_retries: number
  max_output_tokens: number
  public_history_limit: number
  base_url_override: string
  resolved_base_url: string
  resolved_base_url_source: string
  cleanup: {
    enabled: boolean
    interval_hours: number
    retention_days: number
    failed_retention_days: number
    retention_per_target: number
    last_cleanup_at: string | null
    last_cleanup_deleted: number
    last_cleanup_error: string
    next_cleanup_at: string | null
  }
  version: number
  updated_at: string
}

export interface IqTestConfigInput {
  feature_enabled: boolean
  visibility: 'all' | 'admin'
  scheduler_enabled: boolean
  max_concurrency: number
  run_timeout_seconds: number
  max_retries: number
  max_output_tokens: number
  public_history_limit: number
  base_url_override: string
  cleanup: {
    enabled: boolean
    interval_hours: number
    retention_days: number
    failed_retention_days: number
    retention_per_target: number
  }
  version: number
}

export interface IqTestPrompt {
  prompt: string
  prompt_mode: string
  prompt_variants: string[]
  prompt_version: number
  prompt_updated_at: string
  prompt_updated_by: number
  prompt_updated_by_email: string
  version: number
}

export interface IqTestPromptInput {
  prompt: string
  prompt_mode: string
  prompt_variants: string[]
  version: number
}

export interface IqTestStatus {
  queued: number
  running: number
  max_concurrency: number
  scheduler_enabled: boolean
  last_completed_at: string | null
}

export interface IqTestCleanupPreview {
  by_age: number
  failed_by_age: number
  by_count: number
  total: number
  protected_pinned: number
}

export interface IqTestTriggerAllResult {
  queued: number
  skipped: number
}

export const iqTestAdminAPI = {
  async getConfig(): Promise<IqTestConfig> {
    const { data } = await apiClient.get<IqTestConfig>('/admin/iq-test/config')
    return data
  },
  async updateConfig(input: IqTestConfigInput): Promise<IqTestConfig> {
    const { data } = await apiClient.put<IqTestConfig>('/admin/iq-test/config', input)
    return data
  },
  async getPrompt(): Promise<IqTestPrompt> {
    const { data } = await apiClient.get<IqTestPrompt>('/admin/iq-test/prompt')
    return data
  },
  async updatePrompt(input: IqTestPromptInput): Promise<IqTestPrompt> {
    const { data } = await apiClient.put<IqTestPrompt>('/admin/iq-test/prompt', input)
    return data
  },
  async defaultPrompt(): Promise<string> {
    const { data } = await apiClient.get<{ prompt: string }>('/admin/iq-test/prompt/default')
    return data.prompt
  },
  async cleanupPreview(): Promise<IqTestCleanupPreview> {
    const { data } = await apiClient.get<IqTestCleanupPreview>('/admin/iq-test/cleanup/preview')
    return data
  },
  async cleanupNow(): Promise<{ deleted: number }> {
    const { data } = await apiClient.post<{ deleted: number }>('/admin/iq-test/cleanup')
    return data
  },
  async status(): Promise<IqTestStatus> {
    const { data } = await apiClient.get<IqTestStatus>('/admin/iq-test/status')
    return data
  },
  async listTargets(): Promise<IqTestTarget[]> {
    const { data } = await apiClient.get<IqTestTarget[]>('/admin/iq-test/targets')
    return data
  },
  async createTarget(input: IqTestTargetInput): Promise<IqTestTarget> {
    const { data } = await apiClient.post<IqTestTarget>('/admin/iq-test/targets', input)
    return data
  },
  async updateTarget(id: number, input: IqTestTargetInput): Promise<IqTestTarget> {
    const { data } = await apiClient.put<IqTestTarget>(`/admin/iq-test/targets/${id}`, input)
    return data
  },
  async setTargetEnabled(id: number, enabled: boolean): Promise<IqTestTarget> {
    const { data } = await apiClient.put<IqTestTarget>(`/admin/iq-test/targets/${id}/enabled`, { enabled })
    return data
  },
  async deleteTarget(id: number): Promise<void> {
    await apiClient.delete(`/admin/iq-test/targets/${id}`)
  },
  async triggerTarget(id: number): Promise<number> {
    const { data } = await apiClient.post<{ run_id: number }>(`/admin/iq-test/targets/${id}/runs`)
    return data.run_id
  },
  async triggerAll(): Promise<IqTestTriggerAllResult> {
    const { data } = await apiClient.post<IqTestTriggerAllResult>('/admin/iq-test/runs/trigger-all')
    return data
  },
  async listRuns(params: { target_id?: number; status?: string; trigger_type?: string; page?: number; page_size?: number }): Promise<IqTestPaginatedRuns> {
    const { data } = await apiClient.get<IqTestPaginatedRuns>('/admin/iq-test/runs', { params })
    return data
  },
  async runContent(id: number): Promise<string> {
    const { data } = await apiClient.get<{ html: string }>(`/admin/iq-test/runs/${id}/content`)
    return data.html
  },
  async setRunHidden(id: number, hidden: boolean): Promise<void> {
    await apiClient.put(`/admin/iq-test/runs/${id}/hidden`, { hidden })
  },
  async degradeRun(id: number, increment = 20): Promise<void> {
    await apiClient.post(`/admin/iq-test/runs/${id}/degrade`, { increment })
  },
  async restoreRun(id: number, priority: number): Promise<void> {
    await apiClient.post(`/admin/iq-test/runs/${id}/restore`, { priority })
  },
  async pinRun(targetId: number, runId: number | null): Promise<void> {
    await apiClient.put(`/admin/iq-test/targets/${targetId}/pin`, { run_id: runId })
  },
  async deleteRun(id: number): Promise<void> {
    await apiClient.delete(`/admin/iq-test/runs/${id}`)
  },
  async models(apiKeyId: number): Promise<Array<{ id: string; owned_by?: string }>> {
    const { data } = await apiClient.get<{ models: Array<{ id: string; owned_by?: string }> }>('/admin/iq-test/models', {
      params: { api_key_id: apiKeyId },
    })
    return data.models
  },
}

export default iqTestAdminAPI
