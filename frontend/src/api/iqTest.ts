import { apiClient } from './client'

export interface IqTestRunSummary {
  id: number
  finished_at: string | null
  model: string
  reasoning_effort: string
  first_text_ms: number | null
  duration_ms: number | null
  actual_prompt: string
  pinned: boolean
  account_degraded: boolean
}

export interface IqTestOverviewGroup {
  target_id: number
  name: string
  platform: string
  history_count: number
  current: IqTestRunSummary | null
}

export interface IqTestOverview {
  prompt: string
  testing: boolean
  last_completed_at: string | null
  history_limit: number
  groups: IqTestOverviewGroup[]
}

export interface IqTestTargetRuns {
  current_id: number | null
  items: IqTestRunSummary[]
}

export const iqTestAPI = {
  async overview(): Promise<IqTestOverview> {
    const { data } = await apiClient.get<IqTestOverview>('/iq-test/overview')
    return data
  },
  async targetRuns(targetId: number): Promise<IqTestTargetRuns> {
    const { data } = await apiClient.get<IqTestTargetRuns>(`/iq-test/targets/${targetId}/runs`)
    return data
  },
  async runContent(runId: number): Promise<string> {
    const { data } = await apiClient.get<{ html: string }>(`/iq-test/runs/${runId}/content`)
    return data.html
  },
}

export default iqTestAPI
