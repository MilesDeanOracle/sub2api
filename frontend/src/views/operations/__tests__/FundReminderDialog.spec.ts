import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import FundReminderDialog from '../FundReminderDialog.vue'

const { getFundReminder, previewFundReminder, testFundReminder, saveFundReminder, showSuccess } = vi.hoisted(() => ({
  getFundReminder: vi.fn(), previewFundReminder: vi.fn(), testFundReminder: vi.fn(), saveFundReminder: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('@/api/admin/operations', () => ({ getFundReminder, previewFundReminder, testFundReminder, saveFundReminder }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key })
}))

beforeEach(() => {
  vi.resetAllMocks()
  const config = {
    enabled: false, mode: 'fixed', interval_minutes: 30, threshold: 50, cooldown_minutes: 360,
    all_groups: true, base_urls: [], channel: 'email', recipients: [], subject: 'Report', body: '{{results}}'
  }
  getFundReminder.mockResolvedValue({ config, defaults: { ...config } })
})

async function render() {
  const groups = [1, 2, 3].map(id => ({
    base_url: 'https://site' + id + '.example', alias: 'Site ' + id, representative_id: id === 3 ? 0 : id,
    accounts: [{ id, name: 'Account ' + id, groups: [], can_represent: true, schedulable: true, upstream_rate: 1 }]
  }))
  const wrapper = mount(FundReminderDialog, { props: { groups }, global: { stubs: {
    BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' }, LoadingSpinner: true
  } } })
  await flushPromises()
  const click = async (key: string) => {
    const button = wrapper.findAll('button').find(b => b.text() === key)
    expect(button).toBeDefined()
    await button!.trigger('click')
    await flushPromises()
  }
  return { wrapper, click }
}

describe('fund reminders', () => {
  it('limits custom selection to represented groups and converts time units for saving', async () => {
    const { wrapper, click } = await render()
    expect(wrapper.find('#fund-limit').exists()).toBe(false)
    await wrapper.get('[role="switch"]').trigger('click')
    await click('operations.reminder.threshold')
    await wrapper.get('#fund-limit').setValue('25.5')
    await wrapper.get('#fund-interval').setValue('2')
    await wrapper.get('select').setValue('1440')
    await wrapper.get('#fund-cooldown').setValue('5')
    await wrapper.findAll('input[type="radio"]')[1].setValue(true)
    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    expect(checkboxes).toHaveLength(2)
    await click('common.save')
    expect(saveFundReminder).not.toHaveBeenCalled()
    await checkboxes[0].setValue(true)
    await wrapper.get('textarea').setValue('a@example.org，b@example.org\nc@example.org')
    await click('common.save')
    expect(saveFundReminder).toHaveBeenCalledWith(expect.objectContaining({
      enabled: true, mode: 'threshold', threshold: 25.5, interval_minutes: 2880, cooldown_minutes: 300,
      all_groups: false, base_urls: ['https://site1.example'], recipients: ['a@example.org', 'b@example.org', 'c@example.org']
    }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('previews and tests unsaved edits without saving or sending to configured recipients', async () => {
    const { wrapper, click } = await render()
    previewFundReminder.mockResolvedValue({ subject: 'Sample', html: '<p>Sample</p>' })
    await wrapper.get('textarea').setValue('admin@example.org')
    await wrapper.get('input[maxlength="200"]').setValue('Edited')
    await click('operations.reminder.preview')
    expect(wrapper.get('iframe').attributes('srcdoc')).toContain('Sample')
    expect(testFundReminder).not.toHaveBeenCalled()
    await click('operations.reminder.test')
    expect(testFundReminder).not.toHaveBeenCalled()
    await wrapper.get('#fund-test').setValue('test@example.org')
    await click('operations.reminder.test')
    expect(testFundReminder).toHaveBeenCalledWith(expect.objectContaining({
      subject: 'Edited', all_groups: true, recipients: []
    }), 'test@example.org')
    expect(saveFundReminder).not.toHaveBeenCalled()
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })
})
