import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, type PropType } from 'vue'
import AvailableChannelsView from '../AvailableChannelsView.vue'
import Select from '@/components/common/Select.vue'
import type { UserAvailableGroupEntry } from '@/api/channels'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'

const api = vi.hoisted(() => ({
  getAvailable: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn()
}))
vi.mock('@/api/channels', () => ({
  default: { getAvailable: api.getAvailable },
  userChannelsAPI: { getAvailable: api.getAvailable }
}))
vi.mock('@/api/groups', () => ({ default: { getUserGroupRates: api.getUserGroupRates } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: api.showError }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))
enableAutoUnmount(afterEach)

const TableStub = defineComponent({
  props: {
    columns: { type: Object, required: true },
    rows: { type: Array as PropType<UserAvailableGroupEntry[]>, required: true },
    loading: { type: Boolean, required: true },
    viewMode: { type: String, required: true },
    userGroupRates: { type: Object, required: true }
  },
  template:
    '<div class="table-stub" :data-view-mode="viewMode" :data-loading="loading"><slot name="empty" /></div>'
})

function groupRow(
  id: number,
  name: string,
  platform: string,
  models: Array<[string, string]>
): UserAvailableGroupEntry {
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
      is_exclusive: id === 2
    },
    channel: { name: `channel-${id}`, description: '' },
    supported_models: models.map(([modelName, modelPlatform]) => ({
      name: modelName,
      platform: modelPlatform,
      pricing: null
    }))
  }
}

// default: anthropic；vip: composite（openai + anthropic）；budget: openai
const rows = [
  groupRow(1, 'default', 'anthropic', [['claude-sonnet-4-5', 'anthropic'], ['claude-opus-4-1', 'anthropic']]),
  groupRow(2, 'vip', 'composite', [['gpt-5', 'openai'], ['claude-sonnet-4-5', 'anthropic']]),
  groupRow(3, 'budget', 'openai', [['gpt-5-mini', 'openai']])
]

beforeEach(() => {
  vi.clearAllMocks()
  window.localStorage.clear()
  api.getAvailable.mockResolvedValue(rows)
  api.getUserGroupRates.mockResolvedValue({ 1: 0.8 })
})

async function mountView() {
  const wrapper = mount(AvailableChannelsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /></div>' },
        AvailableChannelsTable: TableStub,
        Icon: { props: ['name'], template: '<i :data-icon="name" />' },
        teleport: true
      }
    }
  })
  await flushPromises()
  return wrapper
}

const table = (wrapper: Awaited<ReturnType<typeof mountView>>) => wrapper.getComponent(TableStub)
const rowIds = (wrapper: Awaited<ReturnType<typeof mountView>>) =>
  table(wrapper).props('rows').map((row) => row.group.id)

/** 打开第 index 个下拉（0 分组 / 1 平台 / 2 模型）并选择包含 optionText 的选项。 */
async function choose(wrapper: Awaited<ReturnType<typeof mountView>>, index: number, optionText: string) {
  await wrapper.findAllComponents(Select)[index].get('button').trigger('click')
  const option = wrapper.findAll('[role="option"]').find((element) => element.text().includes(optionText))
  expect(option, `option "${optionText}" should be offered`).toBeDefined()
  await option!.trigger('click')
  await flushPromises()
}

function offeredOptions(wrapper: Awaited<ReturnType<typeof mountView>>, index: number) {
  return wrapper.findAllComponents(Select)[index].props('options').map((option) => option.value)
}

describe('AvailableChannelsView rows', () => {
  it('renders one row per accessible group and joins the personal group rates', async () => {
    const wrapper = await mountView()

    expect(api.getAvailable).toHaveBeenCalledTimes(1)
    expect(rowIds(wrapper)).toEqual([1, 2, 3])
    expect(table(wrapper).props('userGroupRates')).toEqual({ 1: 0.8 })
    expect(table(wrapper).props('columns')).toEqual({
      group: 'availableChannels.columns.group',
      platform: 'availableChannels.columns.platform',
      supportedModels: 'availableChannels.columns.supportedModels'
    })
    expect(table(wrapper).props('viewMode')).toBe('table')
    expect(wrapper.text()).not.toContain('availableChannels.noMatch')
    expect(wrapper.find('[data-testid="available-channels-clear-filters"]').exists()).toBe(false)
  })

  it('keeps showing groups when the personal rates cannot be loaded', async () => {
    api.getUserGroupRates.mockRejectedValue(new Error('network'))
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = await mountView()
    consoleError.mockRestore()

    expect(rowIds(wrapper)).toEqual([1, 2, 3])
    expect(table(wrapper).props('userGroupRates')).toEqual({})
    expect(api.showError).not.toHaveBeenCalled()
  })

  it('reports a failed load and stops the loading state', async () => {
    api.getAvailable.mockRejectedValue(new Error('boom'))
    const wrapper = await mountView()

    expect(api.showError).toHaveBeenCalledTimes(1)
    expect(table(wrapper).props('loading')).toBe(false)
    expect(rowIds(wrapper)).toEqual([])
  })
})

describe('AvailableChannelsView filters', () => {
  it('narrows the rows to the selected group', async () => {
    const wrapper = await mountView()

    await choose(wrapper, 0, 'vip')

    expect(rowIds(wrapper)).toEqual([2])
    expect(table(wrapper).props('rows')[0].supported_models.map((model) => model.name)).toEqual([
      'gpt-5',
      'claude-sonnet-4-5'
    ])
    expect(wrapper.get('[data-testid="available-channels-clear-filters"]').text()).toBe(
      'availableChannels.clearFilters'
    )
  })

  it('keeps only the groups offering the selected model and only that model in them', async () => {
    const wrapper = await mountView()

    await choose(wrapper, 2, 'claude-sonnet-4-5')

    expect(rowIds(wrapper)).toEqual([1, 2])
    expect(
      table(wrapper).props('rows').map((row) => row.supported_models.map((model) => model.name))
    ).toEqual([['claude-sonnet-4-5'], ['claude-sonnet-4-5']])
  })

  it('keeps composite groups under a platform filter but only the models of that platform', async () => {
    const wrapper = await mountView()

    await choose(wrapper, 1, 'Anthropic')

    expect(rowIds(wrapper)).toEqual([1, 2])
    expect(
      table(wrapper).props('rows').map((row) => row.supported_models.map((model) => model.name))
    ).toEqual([['claude-sonnet-4-5', 'claude-opus-4-1'], ['claude-sonnet-4-5']])
  })

  it('offers every platform in catalog order, with the composite group platform last', async () => {
    const wrapper = await mountView()
    const catalogOrder = CONCRETE_PLATFORM_OPTIONS.map((option) => option.value)

    expect(offeredOptions(wrapper, 1)).toEqual([
      ...catalogOrder.filter((platform) => platform === 'anthropic' || platform === 'openai'),
      'composite'
    ])
  })

  it('only offers options that still have a result under the other filters', async () => {
    const wrapper = await mountView()

    await choose(wrapper, 0, 'budget')

    expect(offeredOptions(wrapper, 1)).toEqual(['openai'])
    expect(offeredOptions(wrapper, 2)).toEqual(['gpt-5-mini'])
  })

  it('restores every row when the filters are cleared', async () => {
    const wrapper = await mountView()

    await choose(wrapper, 1, 'OpenAI')
    await choose(wrapper, 2, 'gpt-5')
    expect(rowIds(wrapper)).toEqual([2])

    await wrapper.get('[data-testid="available-channels-clear-filters"]').trigger('click')

    expect(rowIds(wrapper)).toEqual([1, 2, 3])
    expect(wrapper.findAllComponents(Select).map((select) => select.get('button').text())).toEqual([
      'availableChannels.filters.groupPlaceholder',
      'availableChannels.filters.platformPlaceholder',
      'availableChannels.filters.modelPlaceholder'
    ])
  })

  it('shows the no-match state and lets the user leave it', async () => {
    const wrapper = await mountView()
    await choose(wrapper, 0, 'default')
    await choose(wrapper, 2, 'claude-opus-4-1')

    // 刷新后 default 分组不再提供该模型，但别的分组还有：两个筛选各自仍然有效，组合起来为空
    api.getAvailable.mockResolvedValue([
      groupRow(1, 'default', 'anthropic', [['claude-sonnet-4-5', 'anthropic']]),
      groupRow(3, 'budget', 'openai', [['gpt-5-mini', 'openai'], ['claude-opus-4-1', 'openai']])
    ])
    await wrapper.get('[title="common.refresh"]').trigger('click')
    await flushPromises()

    expect(rowIds(wrapper)).toEqual([])
    expect(table(wrapper).text()).toContain('availableChannels.noMatch')

    await wrapper.get('[data-testid="available-channels-empty-clear-filters"]').trigger('click')

    expect(rowIds(wrapper)).toEqual([1, 3])
  })

  it('drops a filter whose value disappeared after a refresh', async () => {
    const wrapper = await mountView()
    await choose(wrapper, 0, 'vip')

    api.getAvailable.mockResolvedValue([rows[0], rows[2]])
    await wrapper.get('[title="common.refresh"]').trigger('click')
    await flushPromises()

    expect(rowIds(wrapper)).toEqual([1, 3])
    expect(wrapper.findAllComponents(Select)[0].get('button').text()).toBe(
      'availableChannels.filters.groupPlaceholder'
    )
  })
})

describe('AvailableChannelsView view mode', () => {
  it('switches between the table and cards and remembers the choice', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-testid="available-channels-view-table"]').attributes('aria-pressed')).toBe('true')

    await wrapper.get('[data-testid="available-channels-view-card"]').trigger('click')

    expect(table(wrapper).attributes('data-view-mode')).toBe('card')
    expect(window.localStorage.getItem('available-channels:view-mode')).toBe('card')
    expect(wrapper.get('[data-testid="available-channels-view-card"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="available-channels-view-table"]').attributes('aria-pressed')).toBe('false')

    await wrapper.get('[data-testid="available-channels-view-table"]').trigger('click')

    expect(table(wrapper).attributes('data-view-mode')).toBe('table')
    expect(window.localStorage.getItem('available-channels:view-mode')).toBe('table')
  })

  it('starts in the view mode remembered from the last visit', async () => {
    window.localStorage.setItem('available-channels:view-mode', 'card')

    const wrapper = await mountView()

    expect(table(wrapper).attributes('data-view-mode')).toBe('card')
  })
})
