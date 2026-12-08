/**
 * 「可用渠道」页的筛选与视图偏好：纯函数，视图调用，单测直接覆盖。
 *
 * 三个筛选项互为约束（faceted）：每个下拉只列出「在其他两维当前选择下仍有结果」的选项，
 * 因此任意可选组合都非空，选中后不需要替用户修正别的筛选。
 */
import type { UserAvailableGroupEntry } from '@/api/channels'

export type AvailableChannelsViewMode = 'table' | 'card'

export interface AvailableChannelsFilters {
  /** 选中的分组 ID；null = 全部分组 */
  groupId: number | null
  /** 选中的平台；'' = 全部平台 */
  platform: string
  /** 选中的模型名；'' = 全部模型 */
  model: string
}

// type 别名（而非 interface）以便赋给 Select 组件的 Record<string, unknown>[] 选项类型。
export type FilterOption = {
  value: string | number
  label: string
}

interface PlatformCatalogEntry {
  value: string
  label: string
}

export const EMPTY_FILTERS: AvailableChannelsFilters = { groupId: null, platform: '', model: '' }

const VIEW_MODE_STORAGE_KEY = 'available-channels:view-mode'

// null 与 '' 表示未选择；0 是合法取值，不能用真值判断。
function hasValue(value: string | number | null): boolean {
  return value !== null && value !== ''
}

export function hasAnyFilter(filters: AvailableChannelsFilters): boolean {
  return hasValue(filters.groupId) || hasValue(filters.platform) || hasValue(filters.model)
}

/**
 * 按筛选裁剪行：选中平台或模型时，行内只保留命中的模型；没有模型命中的分组整行隐藏。
 *
 * 平台筛选下，分组自身平台与所选平台一致时保留该分组的全部模型（它们都属于该平台）；
 * 否则（如 composite 分组）只保留属于所选平台的模型。
 */
export function filterAvailableGroupEntries(
  rows: UserAvailableGroupEntry[],
  filters: AvailableChannelsFilters
): UserAvailableGroupEntry[] {
  const out: UserAvailableGroupEntry[] = []
  for (const row of rows) {
    if (hasValue(filters.groupId) && row.group.id !== filters.groupId) continue
    let models = row.supported_models
    if (hasValue(filters.platform) && row.group.platform !== filters.platform) {
      models = models.filter((m) => m.platform === filters.platform)
    }
    if (hasValue(filters.model)) {
      models = models.filter((m) => m.name === filters.model)
    }
    if (models.length === 0) continue
    out.push(models === row.supported_models ? row : { ...row, supported_models: models })
  }
  return out
}

/** 分组下拉选项：在当前平台/模型筛选下仍有模型的分组，保持接口返回顺序。 */
export function availableGroupOptions(
  rows: UserAvailableGroupEntry[],
  filters: AvailableChannelsFilters
): FilterOption[] {
  return filterAvailableGroupEntries(rows, { ...filters, groupId: null }).map((row) => ({
    value: row.group.id,
    label: row.group.name
  }))
}

/** 分组平台加上 composite 分组内模型所属的具体平台。 */
function collectPlatforms(rows: UserAvailableGroupEntry[]): Set<string> {
  const platforms = new Set<string>()
  for (const row of rows) {
    platforms.add(row.group.platform)
    for (const model of row.supported_models) platforms.add(model.platform)
  }
  return platforms
}

/** 一行里模型所属的平台（去重，按出现顺序）；没有模型时回落到分组自身平台。 */
export function availableRowPlatforms(row: UserAvailableGroupEntry): string[] {
  if (row.supported_models.length === 0) return [row.group.platform]
  const platforms: string[] = []
  for (const model of row.supported_models) {
    if (!platforms.includes(model.platform)) platforms.push(model.platform)
  }
  return platforms
}

/**
 * 平台下拉选项：在当前分组/模型筛选下仍可见的平台；
 * 按平台目录顺序排列，目录外的平台排在最后。
 */
export function availablePlatformOptions(
  rows: UserAvailableGroupEntry[],
  filters: AvailableChannelsFilters,
  catalog: PlatformCatalogEntry[] = []
): FilterOption[] {
  const platforms = collectPlatforms(filterAvailableGroupEntries(rows, { ...filters, platform: '' }))
  const rank = new Map(catalog.map((entry, index) => [entry.value, index]))
  const labels = new Map(catalog.map((entry) => [entry.value, entry.label]))
  return [...platforms]
    .sort((a, b) => (rank.get(a) ?? catalog.length) - (rank.get(b) ?? catalog.length) || a.localeCompare(b))
    .map((id) => ({ value: id, label: labels.get(id) ?? id }))
}

/** 模型下拉选项：在当前分组/平台筛选下仍可见的模型，按名称排序。 */
export function availableModelOptions(
  rows: UserAvailableGroupEntry[],
  filters: AvailableChannelsFilters
): FilterOption[] {
  const names = new Set<string>()
  for (const row of filterAvailableGroupEntries(rows, { ...filters, model: '' })) {
    for (const model of row.supported_models) names.add(model.name)
  }
  return [...names].sort((a, b) => a.localeCompare(b)).map((name) => ({ value: name, label: name }))
}

/**
 * 数据刷新后丢弃已经不存在的筛选项，避免筛选停留在界面上看不见的值上。
 * 各维度只按全量数据判断自身是否还存在；组合后无结果的情况交给空状态提示。
 */
export function retainValidFilters(
  rows: UserAvailableGroupEntry[],
  filters: AvailableChannelsFilters
): AvailableChannelsFilters {
  const modelNames = new Set(rows.flatMap((row) => row.supported_models.map((model) => model.name)))
  return {
    groupId: rows.some((row) => row.group.id === filters.groupId) ? filters.groupId : null,
    platform: collectPlatforms(rows).has(filters.platform) ? filters.platform : '',
    model: modelNames.has(filters.model) ? filters.model : ''
  }
}

export function loadAvailableChannelsViewMode(): AvailableChannelsViewMode {
  if (typeof window === 'undefined') return 'table'
  try {
    return window.localStorage.getItem(VIEW_MODE_STORAGE_KEY) === 'card' ? 'card' : 'table'
  } catch {
    return 'table'
  }
}

export function saveAvailableChannelsViewMode(mode: AvailableChannelsViewMode): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(VIEW_MODE_STORAGE_KEY, mode)
  } catch {
    // 存储不可用（如隐私模式）时只影响下次进入的默认视图
  }
}
