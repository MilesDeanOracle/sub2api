import { createPinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AvailableChannelGroupCard from '../AvailableChannelGroupCard.vue'
import type { UserAvailableGroupEntry } from '@/api/channels'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const stubs = {
  Icon: { props: ['name'], template: '<i :data-icon="name" />' },
  PlatformIcon: { props: ['platform'], template: '<i :data-platform-icon="platform" />' },
  GroupBadge: {
    props: ['name', 'rateMultiplier', 'userRateMultiplier'],
    template: '<span data-group-badge>{{ name }}:{{ rateMultiplier }}:{{ userRateMultiplier }}</span>',
  },
  SupportedModelChip: {
    props: ['model', 'noPricingLabel', 'showPlatform', 'priceUnit'],
    template:
      '<span data-model-chip :data-show-platform="showPlatform" :data-price-unit="priceUnit">{{ model.name }}:{{ noPricingLabel }}</span>',
  },
}

function entry(overrides: Partial<UserAvailableGroupEntry> = {}): UserAvailableGroupEntry {
  return {
    group: {
      id: 7,
      name: 'vip',
      platform: 'composite',
      subscription_type: 'subscription',
      rate_multiplier: 0.5,
      peak_rate_enabled: false,
      peak_start: '',
      peak_end: '',
      peak_rate_multiplier: 1,
      is_exclusive: true,
    },
    channel: { name: 'Primary channel', description: '' },
    supported_models: [
      { name: 'gpt-a', platform: 'openai', pricing: null },
      { name: 'claude-a', platform: 'anthropic', pricing: null },
    ],
    ...overrides,
  }
}

function mountCard(row: UserAvailableGroupEntry) {
  return mount(AvailableChannelGroupCard, {
    props: {
      row,
      modelsLabel: 'Models and pricing',
      pricingKeyPrefix: 'availableChannels.pricing',
      noPricingLabel: 'No pricing',
      noModelsLabel: 'No models',
      userGroupRates: { 7: 0.25 },
    },
    global: { plugins: [createPinia()], stubs },
  })
}

describe('AvailableChannelGroupCard', () => {
  it('shows the group with its personal rate, channel, platforms and models', () => {
    const card = mountCard(entry()).get('[data-testid="available-channel-group-card"]')

    expect(card.get('[data-group-badge]').text()).toBe('vip:0.5:0.25')
    expect(card.text()).toContain('availableChannels.exclusive')
    expect(card.get('[data-testid="available-channel-via"]').text()).toBe(
      'availableChannels.viaChannel'
    )
    expect(
      card.findAll('[data-platform-icon]').map((icon) => icon.attributes('data-platform-icon'))
    ).toEqual(['openai', 'anthropic'])
    expect(card.text()).toContain('Models and pricing')
    expect(card.text()).toContain('(2)')
    expect(card.findAll('[data-model-chip]').map((chip) => chip.text())).toEqual([
      'gpt-a:No pricing',
      'claude-a:No pricing',
    ])
  })

  it('leaves out the channel line and the peak chip when the group has neither', () => {
    const card = mountCard(entry({ channel: null })).get('[data-testid="available-channel-group-card"]')

    expect(card.find('[data-testid="available-channel-via"]').exists()).toBe(false)
    expect(card.find('[data-testid="available-channel-peak-rate"]').exists()).toBe(false)
  })

  it('does not tag models with a platform in an ordinary group', () => {
    const card = mountCard(
      entry({
        group: { ...entry().group, platform: 'anthropic' },
        supported_models: [{ name: 'claude-a', platform: 'anthropic', pricing: null }],
      })
    )

    expect(card.get('[data-model-chip]').attributes('data-show-platform')).toBe('false')
    expect(card.findAll('[data-platform-icon]')).toHaveLength(1)
  })

  it('passes the group price unit down to every model chip', () => {
    const card = mountCard(entry({ group: { ...entry().group, price_unit: '¥' } }))

    expect(
      card.findAll('[data-model-chip]').map((chip) => chip.attributes('data-price-unit'))
    ).toEqual(['¥', '¥'])
  })

  it('shows the placeholder when the group lists no models', () => {
    const card = mountCard(entry({ supported_models: [] }))

    expect(card.text()).toContain('No models')
    expect(card.text()).toContain('(0)')
    // 没有模型时平台回落到分组自身平台
    expect(card.findAll('[data-platform-icon]')).toHaveLength(1)
  })
})
