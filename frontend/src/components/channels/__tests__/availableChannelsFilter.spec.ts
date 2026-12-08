import { describe, expect, it } from 'vitest'
import type { UserAvailableGroupEntry, UserSupportedModel } from '@/api/channels'
import {
  EMPTY_FILTERS,
  availableGroupOptions,
  availableModelOptions,
  availablePlatformOptions,
  availableRowPlatforms,
  filterAvailableGroupEntries,
  hasAnyFilter,
  loadAvailableChannelsViewMode,
  retainValidFilters,
  saveAvailableChannelsViewMode
} from '../availableChannelsFilter'

function groupRow(
  id: number,
  name: string,
  platform: string,
  models: Array<[string, string]>
): UserAvailableGroupEntry {
  const supported_models: UserSupportedModel[] = models.map(
    ([modelName, modelPlatform]) => ({ name: modelName, platform: modelPlatform, pricing: null })
  )
  return {
    group: {
      id,
      name,
      platform,
      subscription_type: 'standard',
      rate_multiplier: 1,
      peak_rate_enabled: false,
      peak_start: '',
      peak_end: '',
      peak_rate_multiplier: 1,
      is_exclusive: false
    },
    channel: null,
    supported_models
  }
}

// default: anthropic / claude-a, claude-b；vip: composite / gpt-a(openai), claude-a(anthropic)；
// budget: openai / gpt-a
const rows = [
  groupRow(1, 'default', 'anthropic', [['claude-a', 'anthropic'], ['claude-b', 'anthropic']]),
  groupRow(2, 'vip', 'composite', [['gpt-a', 'openai'], ['claude-a', 'anthropic']]),
  groupRow(3, 'budget', 'openai', [['gpt-a', 'openai']])
]

const catalog = [
  { value: 'openai', label: 'OpenAI' },
  { value: 'anthropic', label: 'Anthropic' }
]

const groupIds = (list: UserAvailableGroupEntry[]) => list.map((row) => row.group.id)
const modelNames = (row: UserAvailableGroupEntry) => row.supported_models.map((model) => model.name)

describe('filterAvailableGroupEntries', () => {
  it('returns the same rows untouched when no filter is active', () => {
    const out = filterAvailableGroupEntries(rows, EMPTY_FILTERS)

    expect(out).toEqual(rows)
    expect(out[0]).toBe(rows[0])
  })

  it('keeps only the selected group', () => {
    const out = filterAvailableGroupEntries(rows, { ...EMPTY_FILTERS, groupId: 2 })

    expect(groupIds(out)).toEqual([2])
    expect(modelNames(out[0])).toEqual(['gpt-a', 'claude-a'])
  })

  it('keeps every model of a group whose own platform is the selected one', () => {
    const out = filterAvailableGroupEntries(rows, { ...EMPTY_FILTERS, platform: 'anthropic' })

    expect(groupIds(out)).toEqual([1, 2])
    expect(out[0]).toBe(rows[0])
    expect(modelNames(out[1])).toEqual(['claude-a'])
  })

  it('hides groups without the selected model and keeps only that model in the rest', () => {
    const out = filterAvailableGroupEntries(rows, { ...EMPTY_FILTERS, model: 'claude-a' })

    expect(groupIds(out)).toEqual([1, 2])
    expect(out.map(modelNames)).toEqual([['claude-a'], ['claude-a']])
  })

  it('combines filters and yields nothing when the selection cannot coexist', () => {
    const out = filterAvailableGroupEntries(rows, {
      ...EMPTY_FILTERS,
      groupId: 3,
      platform: 'anthropic'
    })

    expect(out).toEqual([])
  })
})

describe('faceted filter options', () => {
  it('lists groups that still have models under the other filters', () => {
    expect(availableGroupOptions(rows, EMPTY_FILTERS).map((option) => option.value)).toEqual([1, 2, 3])
    expect(
      availableGroupOptions(rows, { ...EMPTY_FILTERS, platform: 'anthropic' }).map(
        (option) => option.value
      )
    ).toEqual([1, 2])
    expect(
      availableGroupOptions(rows, { ...EMPTY_FILTERS, model: 'claude-b' }).map((option) => option)
    ).toEqual([{ value: 1, label: 'default' }])
  })

  it('lists platforms in catalog order with catalog labels, unknown platforms last', () => {
    const mixed = [
      ...rows,
      groupRow(4, 'other', 'acme', [['acme-1', 'acme']])
    ]

    expect(availablePlatformOptions(mixed, EMPTY_FILTERS, catalog)).toEqual([
      { value: 'openai', label: 'OpenAI' },
      { value: 'anthropic', label: 'Anthropic' },
      { value: 'acme', label: 'acme' },
      { value: 'composite', label: 'composite' }
    ])
  })

  it('only offers platforms that still have a model under the other filters', () => {
    expect(availablePlatformOptions(rows, { ...EMPTY_FILTERS, groupId: 3 }, catalog)).toEqual([
      { value: 'openai', label: 'OpenAI' }
    ])
    // claude-a 只在 anthropic 分组和 composite 分组里出现：后者的分组平台也是可筛选的值
    expect(
      availablePlatformOptions(rows, { ...EMPTY_FILTERS, model: 'claude-a' }, catalog).map(
        (option) => option.value
      )
    ).toEqual(['anthropic', 'composite'])
  })

  it('lists the models still visible under the other filters, sorted by name', () => {
    expect(availableModelOptions(rows, EMPTY_FILTERS).map((option) => option.value)).toEqual([
      'claude-a',
      'claude-b',
      'gpt-a'
    ])
    expect(
      availableModelOptions(rows, { ...EMPTY_FILTERS, platform: 'openai' }).map(
        (option) => option.value
      )
    ).toEqual(['gpt-a'])
  })
})

describe('retainValidFilters', () => {
  it('keeps filters that still exist after a refresh', () => {
    const filters = { groupId: 2, platform: 'anthropic', model: 'claude-a' }

    expect(retainValidFilters(rows, filters)).toEqual(filters)
  })

  it('drops the group, platform and model separately when they are gone', () => {
    // 刷新后：分组 2 没了、anthropic 不再出现、claude-b 没了
    const refreshed = [groupRow(3, 'budget', 'openai', [['gpt-a', 'openai']])]

    expect(
      retainValidFilters(refreshed, { groupId: 2, platform: 'anthropic', model: 'claude-b' })
    ).toEqual(EMPTY_FILTERS)
  })

  it('treats id 0 and an empty selection differently', () => {
    const zero = [groupRow(0, 'zero', 'openai', [['gpt-a', 'openai']])]

    expect(retainValidFilters(zero, { groupId: 0, platform: '', model: '' }).groupId).toBe(0)
    expect(hasAnyFilter({ groupId: 0, platform: '', model: '' })).toBe(true)
    expect(hasAnyFilter(EMPTY_FILTERS)).toBe(false)
  })
})

describe('availableRowPlatforms', () => {
  it('returns the distinct model platforms in order of appearance', () => {
    expect(availableRowPlatforms(rows[1])).toEqual(['openai', 'anthropic'])
    expect(availableRowPlatforms(rows[0])).toEqual(['anthropic'])
  })

  it('falls back to the group platform when a row has no models', () => {
    expect(availableRowPlatforms(groupRow(9, 'empty', 'gemini', []))).toEqual(['gemini'])
  })
})

describe('view mode preference', () => {
  it('defaults to table and remembers the last choice', () => {
    window.localStorage.removeItem('available-channels:view-mode')

    expect(loadAvailableChannelsViewMode()).toBe('table')

    saveAvailableChannelsViewMode('card')
    expect(window.localStorage.getItem('available-channels:view-mode')).toBe('card')
    expect(loadAvailableChannelsViewMode()).toBe('card')

    saveAvailableChannelsViewMode('table')
    expect(loadAvailableChannelsViewMode()).toBe('table')
  })

  it('ignores unknown stored values', () => {
    window.localStorage.setItem('available-channels:view-mode', 'poster')

    expect(loadAvailableChannelsViewMode()).toBe('table')
  })
})
