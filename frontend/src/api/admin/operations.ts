import { apiClient } from '../client'

export interface UpstreamBalance {
  alias: string
  base_url: string
  account_id: number
  account_name: string
  account_count: number
  balance: number | null
  unit: string
  kind: 'wallet' | 'quota' | 'subscription' | 'remaining' | 'unknown'
  status: 'ok' | 'failed' | 'unsupported'
  error?: string
  http_status?: number
  queried_at?: string
}

export interface FundAccount {
  id: number
  name: string
  upstream_rate: number | null
  schedulable: boolean
  groups: string[]
  can_represent: boolean
}

export interface FundGroup {
  base_url: string
  alias: string
  representative_id: number
  accounts: FundAccount[]
}

const fundsPath = '/admin/accounts/operations-funds'
const reminderPath = fundsPath + '/reminder'

export interface FundReminder {
  enabled: boolean
  interval_minutes: number
  all_groups: boolean
  base_urls: string[]
  mode: 'fixed' | 'threshold'
  threshold: number
  cooldown_minutes: number
  channel: 'email'
  recipients: string[]
  subject: string
  body: string
}

export interface FundEmailPreview {
  subject: string
  html: string
}

export async function getFundReminder() {
  const { data } = await apiClient.get<{ config: FundReminder, defaults: FundReminder }>(reminderPath)
  return data
}

export async function saveFundReminder(config: FundReminder) {
  await apiClient.put(reminderPath, config)
}

export async function previewFundReminder(config: FundReminder) {
  const { data } = await apiClient.post<FundEmailPreview>(reminderPath + '/preview', config)
  return data
}

export async function testFundReminder(config: FundReminder, to: string) {
  await apiClient.post(reminderPath + '/test', { config, to }, { timeout: 125000 })
}

export async function getFundGroups(signal?: AbortSignal): Promise<FundGroup[]> {
  const { data } = await apiClient.get<{ items: FundGroup[] }>(fundsPath, { signal })
  return data.items
}

export async function updateFundGroup(
  baseURL: string, accountID: number, change: { alias: string } | { representative: true }
) {
  await apiClient.put(fundsPath, { base_url: baseURL, account_id: accountID, ...change })
}

export async function getUpstreamBalances(signal?: AbortSignal): Promise<UpstreamBalance[]> {
  const { data } = await apiClient.get<{ items: UpstreamBalance[] }>('/admin/accounts/operations-balances', { signal })
  return data.items
}
