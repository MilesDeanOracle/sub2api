/**
 * User Channels API endpoints (non-admin)
 * 用户侧「可用渠道」聚合查询：用户可访问的分组（一个分组一条）+ 此刻支持的模型（含实收定价）。
 */

import { apiClient } from './client'
import type { BillingMode } from '@/constants/channel'

export interface UserAvailableGroup {
  id: number
  name: string
  platform: string
  /** 'standard' | 'subscription' — 订阅分组视觉加深，和 API 密钥页保持一致。 */
  subscription_type: string
  /** 分组默认倍率。用户专属倍率（若有）通过 /groups/rates 获取后在前端 join。 */
  rate_multiplier: number
  /** 定价展示单位（如 ¥）；空字符串表示默认 "$"，仅影响展示。 */
  price_unit?: string
  peak_rate_enabled: boolean
  peak_start: string
  peak_end: string
  peak_rate_multiplier: number
  /** true = 专属分组（小范围授权）；false = 公开分组。 */
  is_exclusive: boolean
}

export interface UserPricingInterval {
  min_tokens: number
  max_tokens: number | null
  tier_label?: string
  input_price: number | null
  output_price: number | null
  cache_write_price: number | null
  cache_write_1h_price?: number | null
  cache_write_12h_price?: number | null
  cache_read_price: number | null
  input_multiplier?: number | null
  output_multiplier?: number | null
  cache_write_multiplier?: number | null
  cache_read_multiplier?: number | null
  per_request_price: number | null
}

export interface UserSupportedModelPricing {
  billing_mode: BillingMode
  input_price: number | null
  output_price: number | null
  cache_write_price: number | null
  cache_write_1h_price?: number | null
  cache_write_12h_price?: number | null
  cache_read_price: number | null
  reasoning_effort_multipliers?: Record<string, number> | null
  image_input_price: number | null
  image_output_price: number | null
  per_request_price: number | null
  intervals: UserPricingInterval[]
}

export interface UserSupportedModel {
  name: string
  platform: string
  pricing: UserSupportedModelPricing | null
}

/** 分组所属渠道的名称信息，仅作次要展示；分组没有关联启用中的渠道时为 null。 */
export interface UserAvailableChannelRef {
  name: string
  description: string
}

/**
 * 「可用渠道」的一行：一个分组及其此刻支持的模型。
 * 模型来自分组内可调度账号的白名单（与 /v1/models 同口径）；定价为在该分组内的实收价，
 * composite 分组按具体平台展开，每个模型带自己的 platform。
 */
export interface UserAvailableGroupEntry {
  group: UserAvailableGroup
  channel: UserAvailableChannelRef | null
  supported_models: UserSupportedModel[]
}

/** 列出当前用户可见的「可用渠道」（与 /groups/available 的分组范围一致，返回平数组）。 */
export async function getAvailable(options?: { signal?: AbortSignal }): Promise<UserAvailableGroupEntry[]> {
  const { data } = await apiClient.get<UserAvailableGroupEntry[]>('/channels/available', {
    signal: options?.signal
  })
  return data
}

export const userChannelsAPI = { getAvailable }

export default userChannelsAPI
