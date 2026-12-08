import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { createPinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AvailableChannelsTable from '../AvailableChannelsTable.vue'
import type { UserAvailableGroupEntry } from '@/api/channels'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AvailableChannelsTable.vue')
const componentSource = readFileSync(componentPath, 'utf8')

const rows: UserAvailableGroupEntry[] = [
  {
    group: {
      id: 1,
      name: 'Exclusive Pro',
      platform: 'anthropic',
      subscription_type: 'standard',
      rate_multiplier: 1.2,
      peak_rate_enabled: true,
      peak_start: '08:00',
      peak_end: '10:00',
      peak_rate_multiplier: 1.5,
      is_exclusive: true,
    },
    channel: { name: 'Primary channel', description: 'Fast and reliable access' },
    supported_models: [
      { name: 'claude-test', platform: 'anthropic', pricing: null },
      {
        name: 'claude-opus',
        platform: 'anthropic',
        pricing: {
          billing_mode: 'token',
          input_price: 3e-6,
          output_price: 1.5e-5,
          cache_write_price: null,
          cache_read_price: null,
          image_input_price: null,
          image_output_price: null,
          per_request_price: null,
          intervals: []
        },
      },
    ],
  },
  {
    group: {
      id: 2,
      name: 'Composite',
      platform: 'composite',
      subscription_type: 'subscription',
      rate_multiplier: 1,
      peak_rate_enabled: false,
      peak_start: '',
      peak_end: '',
      peak_rate_multiplier: 1,
      is_exclusive: false,
    },
    channel: null,
    supported_models: [
      { name: 'gpt-a', platform: 'openai', pricing: null },
      { name: 'claude-a', platform: 'anthropic', pricing: null },
    ],
  },
]

const baseProps = {
  columns: { group: 'Group', platform: 'Platform', supportedModels: 'Models and pricing' },
  rows,
  loading: false,
  pricingKeyPrefix: 'availableChannels.pricing',
  noPricingLabel: 'No pricing',
  noModelsLabel: 'No models',
  userGroupRates: { 1: 0.8 },
}

const stubs = {
  Icon: { props: ['name'], template: '<i :data-icon="name" />' },
  PlatformIcon: { props: ['platform'], template: '<i :data-platform-icon="platform" />' },
  GroupBadge: {
    props: ['name', 'rateMultiplier', 'userRateMultiplier', 'truncate'],
    template:
      '<span data-group-badge :data-truncate="truncate">{{ name }}:{{ rateMultiplier }}:{{ userRateMultiplier }}</span>',
  },
  SupportedModelChip: {
    props: ['model', 'noPricingLabel', 'showPlatform', 'pricingKeyPrefix'],
    template:
      '<span data-model-chip :data-show-platform="showPlatform">{{ model.name }}@{{ model.platform }}:{{ noPricingLabel }}:{{ pricingKeyPrefix }}</span>',
  },
}

function mountTable(props: Record<string, unknown> = {}, slots: Record<string, string> = {}) {
  return mount(AvailableChannelsTable, {
    props: { ...baseProps, ...props },
    slots,
    global: { plugins: [createPinia()], stubs },
  })
}

const platformBadges = (element: Element) =>
  element.querySelectorAll('[data-platform-icon]').length

describe('AvailableChannelsTable scroll integration', () => {
  // #4555：根元素必须是 TablePageLayout 滚动链约定的 .table-wrapper，
  // 否则内容超出视口高度时被外层 overflow-hidden 裁剪且没有滚动条。
  it('mounts the table on the .table-wrapper scroll hook', () => {
    const wrapper = mountTable()

    expect(wrapper.classes()).toContain('table-wrapper')
    expect(wrapper.element.firstElementChild?.tagName).toBe('TABLE')
  })

  it('does not clip content with its own overflow-hidden card wrapper', () => {
    expect(componentSource).not.toMatch(/<div class="card overflow-hidden">/)
  })
})

describe('AvailableChannelsTable table mode', () => {
  it('renders one row per group with the group, platform and models columns', () => {
    const wrapper = mountTable()
    const desktop = wrapper.get('[data-testid="desktop-channels"]')

    // TablePageLayout has a more-specific `display: table` rule for descendants,
    // so these display utilities must remain important at both breakpoints.
    expect(desktop.classes()).toContain('!hidden')
    expect(desktop.classes()).toContain('lg:!table')
    expect(desktop.findAll('thead th').map((th) => th.text())).toEqual([
      'Group',
      'Platform',
      'Models and pricing',
    ])
    expect(desktop.findAll('tbody tr')).toHaveLength(2)
    expect(desktop.findAll('[data-group-badge]').map((badge) => badge.text())).toEqual([
      'Exclusive Pro:1.2:0.8',
      'Composite:1:',
    ])
    expect(desktop.findAll('[data-group-badge]')[0].attributes('data-truncate')).toBe('false')
    expect(desktop.text()).toContain('availableChannels.exclusive')
    expect(desktop.text()).toContain('availableChannels.public')
  })

  it('keeps the channel name as secondary text and omits it without a channel', () => {
    const desktop = mountTable().get('[data-testid="desktop-channels"]')
    const via = desktop.findAll('[data-testid="available-channel-via"]')

    expect(via).toHaveLength(1)
    expect(via[0].text()).toBe('availableChannels.viaChannel')
  })

  it('shows the peak rate window next to groups that have one', () => {
    const desktop = mountTable().get('[data-testid="desktop-channels"]')
    const peak = desktop.findAll('[data-testid="available-channel-peak-rate"]')

    expect(peak).toHaveLength(1)
    expect(peak[0].get('[data-icon="clock"]')).toBeTruthy()
    expect(peak[0].text()).toContain('08:00-10:00 ×1.5')
  })

  it('lists the distinct platforms of the models in each row', () => {
    const cells = mountTable().get('[data-testid="desktop-channels"]').findAll('tbody tr')

    expect(platformBadges(cells[0].findAll('td')[1].element)).toBe(1)
    expect(platformBadges(cells[1].findAll('td')[1].element)).toBe(2)
    expect(cells[1].findAll('td')[1].text()).toContain('openai')
    expect(cells[1].findAll('td')[1].text()).toContain('anthropic')
  })

  it('tags models with their platform only in composite rows', () => {
    const cells = mountTable().get('[data-testid="desktop-channels"]').findAll('tbody tr')
    const plain = cells[0].findAll('td')[2].findAll('[data-model-chip]')
    const composite = cells[1].findAll('td')[2].findAll('[data-model-chip]')

    expect(plain.map((chip) => chip.text())).toEqual([
      'claude-test@anthropic:No pricing:availableChannels.pricing',
      'claude-opus@anthropic:No pricing:availableChannels.pricing',
    ])
    expect(plain.every((chip) => chip.attributes('data-show-platform') === 'false')).toBe(true)
    expect(composite.map((chip) => chip.attributes('data-show-platform'))).toEqual(['true', 'true'])
  })

  it('provides loading and empty states on both responsive surfaces', async () => {
    const wrapper = mountTable({ loading: true, rows: [] }, { empty: '<p class="empty-slot">No channels</p>' })

    expect(wrapper.get('[data-testid="desktop-channels"] [data-icon="refresh"]')).toBeTruthy()
    expect(wrapper.get('[data-testid="mobile-channels"] [data-testid="group-cards-loading"] [data-icon="refresh"]')).toBeTruthy()

    await wrapper.setProps({ loading: false })

    expect(wrapper.get('[data-testid="desktop-channels"]').text()).toContain('No channels')
    expect(wrapper.get('[data-testid="mobile-channels"] [data-testid="group-cards-empty"]').text()).toContain('No channels')
  })
})

describe('AvailableChannelsTable card surfaces', () => {
  it('falls back to a single-column card list below lg in table mode', () => {
    const wrapper = mountTable()
    const mobile = wrapper.get('[data-testid="mobile-channels"]')

    expect(mobile.classes()).toContain('lg:hidden')
    expect(mobile.classes()).toContain('flex-col')
    expect(mobile.findAll('[data-testid="available-channel-group-card"]')).toHaveLength(2)
  })

  it('replaces the table with a card grid at every width in card mode', () => {
    const wrapper = mountTable({ viewMode: 'card' })
    const cards = wrapper.get('[data-testid="card-channels"]')

    expect(wrapper.find('[data-testid="desktop-channels"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mobile-channels"]').exists()).toBe(false)
    expect(wrapper.element.firstElementChild).toBe(cards.element)
    expect(cards.classes()).toContain('grid')
    expect(cards.classes()).toContain('md:grid-cols-2')
    expect(cards.findAll('[data-testid="available-channel-group-card"]')).toHaveLength(2)
  })

  it('switches between the table and the card grid when the view mode changes', async () => {
    const wrapper = mountTable()

    await wrapper.setProps({ viewMode: 'card' })
    expect(wrapper.find('[data-testid="card-channels"]').exists()).toBe(true)

    await wrapper.setProps({ viewMode: 'table' })
    expect(wrapper.find('[data-testid="card-channels"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="desktop-channels"]').exists()).toBe(true)
  })

  it('provides loading and empty states on the card surface', async () => {
    const wrapper = mountTable(
      { viewMode: 'card', loading: true, rows: [] },
      { empty: '<p class="empty-slot">No matching groups</p>' }
    )

    expect(wrapper.get('[data-testid="card-channels"] [data-testid="group-cards-loading"] [data-icon="refresh"]')).toBeTruthy()

    await wrapper.setProps({ loading: false })

    expect(wrapper.get('[data-testid="card-channels"] [data-testid="group-cards-empty"]').text()).toContain('No matching groups')
  })
})
