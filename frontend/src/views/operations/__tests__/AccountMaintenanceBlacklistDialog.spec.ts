import { describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import AccountMaintenanceBlacklistDialog from '../AccountMaintenanceBlacklistDialog.vue'
import type {
  AccountMaintenanceBlacklist,
  AccountMaintenanceBlacklistOptions
} from '@/api/admin/accountMaintenance'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key
    })
  }
})

const options: AccountMaintenanceBlacklistOptions = {
  groups: [
    {
      id: 7,
      name: 'Group A',
      accounts: [
        { id: 101, name: 'Account A1', platform: 'openai' },
        { id: 102, name: 'Account A2', platform: 'openai' },
        { id: 103, name: 'Account A3', platform: 'openai' }
      ]
    },
    { id: 8, name: 'Group B', accounts: [{ id: 201, name: 'Account B1', platform: 'anthropic' }] },
    { id: 9, name: 'Group Empty', accounts: [] }
  ],
  ungrouped_accounts: [{ id: 301, name: 'Account U1', platform: 'gemini' }]
}

const emptyBlacklist = (): AccountMaintenanceBlacklist => ({ group_ids: [], account_ids: [] })

type DialogProps = InstanceType<typeof AccountMaintenanceBlacklistDialog>['$props']

function mountDialog(props: Partial<DialogProps> = {}) {
  return mount(AccountMaintenanceBlacklistDialog, {
    props: {
      show: true,
      blacklist: emptyBlacklist(),
      options,
      loading: false,
      error: '',
      saving: false,
      ...props
    },
    global: {
      stubs: { teleport: true }
    }
  })
}

const groupCheckboxes = (wrapper: VueWrapper) =>
  wrapper.findAll('[data-testid="account-maintenance-blacklist-group"]')
const accountCheckboxes = (wrapper: VueWrapper) =>
  wrapper.findAll('[data-testid="account-maintenance-blacklist-account"]')
const rowNames = (wrapper: VueWrapper) =>
  wrapper
    .findAll('[data-testid="account-maintenance-blacklist-account-row"]')
    .map(row => row.text().replace(/#\d+$/, ''))
const saveButton = (wrapper: VueWrapper) =>
  wrapper.get('[data-testid="account-maintenance-blacklist-save"]')
const expandAllButton = (wrapper: VueWrapper) =>
  wrapper
    .findAll('button')
    .find(button => /BlacklistExpandAll|BlacklistCollapseAll/.test(button.text()))!

const checkbox = (wrapper: VueWrapper) => wrapper.element as HTMLInputElement

async function clickSave(wrapper: VueWrapper) {
  await saveButton(wrapper).trigger('click')
  return wrapper.emitted('save')?.[0]?.[0] as AccountMaintenanceBlacklist
}

describe('Account maintenance blacklist dialog', () => {
  it('seeds the draft from the saved blacklist', () => {
    const wrapper = mountDialog({ blacklist: { group_ids: [7], account_ids: [201, 999] } })

    expect(checkbox(groupCheckboxes(wrapper)[0]).checked).toBe(true)
    expect(checkbox(groupCheckboxes(wrapper)[1]).indeterminate).toBe(true)
    const accounts = accountCheckboxes(wrapper)
    expect(checkbox(accounts[0]).checked).toBe(true)
    expect(checkbox(accounts[0]).disabled).toBe(true)
    expect(checkbox(accounts[3]).checked).toBe(true)
    expect(wrapper.get('[data-testid="account-maintenance-blacklist-stale"]').text()).toContain(
      'operationsConsole.accountMaintenanceBlacklistStaleAccount:{"id":999}'
    )
    expect(wrapper.get('[data-testid="account-maintenance-blacklist-summary"]').text()).toContain(
      '"groups":1,"accounts":2'
    )
    wrapper.unmount()
  })

  it('toggles a single account and emits it on save', async () => {
    const wrapper = mountDialog()

    await accountCheckboxes(wrapper)[1].setValue(true)

    expect(checkbox(groupCheckboxes(wrapper)[0]).indeterminate).toBe(true)
    expect(await clickSave(wrapper)).toEqual({ group_ids: [], account_ids: [102] })
    wrapper.unmount()
  })

  it('checking a group covers its accounts and unchecking it drops their own entries', async () => {
    const wrapper = mountDialog({ blacklist: { group_ids: [], account_ids: [101] } })

    expect(checkbox(groupCheckboxes(wrapper)[0]).indeterminate).toBe(true)
    await groupCheckboxes(wrapper)[0].setValue(true)
    expect(
      accountCheckboxes(wrapper)
        .slice(0, 3)
        .every(input => checkbox(input).checked && checkbox(input).disabled)
    ).toBe(true)

    await groupCheckboxes(wrapper)[0].setValue(false)
    expect(checkbox(accountCheckboxes(wrapper)[0]).checked).toBe(false)
    expect(await clickSave(wrapper)).toEqual({ group_ids: [], account_ids: [] })
    wrapper.unmount()
  })

  it('lets ungrouped accounts be ticked one by one', async () => {
    const wrapper = mountDialog()

    expect(groupCheckboxes(wrapper)).toHaveLength(3)
    await accountCheckboxes(wrapper)[4].setValue(true)

    expect(await clickSave(wrapper)).toEqual({ group_ids: [], account_ids: [301] })
    wrapper.unmount()
  })

  it('filters groups and accounts by name or ID', async () => {
    const wrapper = mountDialog()
    const search = wrapper.get('input[placeholder]')

    await search.setValue('B1')
    expect(groupCheckboxes(wrapper)).toHaveLength(1)
    expect(rowNames(wrapper)).toEqual(['Account B1'])

    await search.setValue('#102')
    expect(rowNames(wrapper)).toEqual(['Account A2'])

    await search.setValue('Group A')
    expect(rowNames(wrapper)).toEqual(['Account A1', 'Account A2', 'Account A3'])

    await search.setValue('nothing-matches')
    expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceBlacklistNoMatch')
    wrapper.unmount()
  })

  it('collapses and expands groups', async () => {
    const wrapper = mountDialog()
    const toggles = wrapper.findAll(
      'button[aria-label^="operationsConsole.accountMaintenanceBlacklistToggleGroup"]'
    )
    expect(toggles).toHaveLength(2)

    await toggles[0].trigger('click')
    expect(accountCheckboxes(wrapper)).toHaveLength(2)

    await wrapper
      .get('button[aria-label="operationsConsole.accountMaintenanceBlacklistToggleUngrouped"]')
      .trigger('click')
    expect(accountCheckboxes(wrapper)).toHaveLength(1)
    expect(expandAllButton(wrapper).text()).toBe('operationsConsole.accountMaintenanceBlacklistCollapseAll')

    await expandAllButton(wrapper).trigger('click')
    expect(accountCheckboxes(wrapper)).toHaveLength(0)
    expect(expandAllButton(wrapper).text()).toBe('operationsConsole.accountMaintenanceBlacklistExpandAll')

    await expandAllButton(wrapper).trigger('click')
    expect(accountCheckboxes(wrapper)).toHaveLength(5)
    wrapper.unmount()
  })

  it('clears the draft', async () => {
    const wrapper = mountDialog({ blacklist: { group_ids: [7], account_ids: [301] } })

    await wrapper.get('[data-testid="account-maintenance-blacklist-clear"]').trigger('click')

    expect(await clickSave(wrapper)).toEqual({ group_ids: [], account_ids: [] })
    wrapper.unmount()
  })

  it('drops entries that no longer exist from the saved payload', async () => {
    const wrapper = mountDialog({ blacklist: { group_ids: [7, 555], account_ids: [999] } })

    expect(await clickSave(wrapper)).toEqual({ group_ids: [7], account_ids: [] })
    wrapper.unmount()
  })

  it('shows an empty state when there is nothing to select', () => {
    const wrapper = mountDialog({ options: { groups: [], ungrouped_accounts: [] } })

    expect(wrapper.text()).toContain('operationsConsole.accountMaintenanceBlacklistEmpty')
    wrapper.unmount()
  })

  it('shows the load error, blocks saving and retries on request', async () => {
    const wrapper = mountDialog({ options: null, error: 'boom' })

    expect(wrapper.text()).toContain('boom')
    expect((saveButton(wrapper).element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.get('[data-testid="account-maintenance-blacklist-retry"]').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    wrapper.unmount()
  })

  it('emits close from the dialog close button', async () => {
    const wrapper = mountDialog()

    await wrapper.get('button[aria-label="Close modal"]').trigger('click')

    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('re-seeds the draft when the dialog is reopened', async () => {
    const wrapper = mountDialog({ show: false, options: null })
    expect(wrapper.find('[data-testid="account-maintenance-blacklist-list"]').exists()).toBe(false)

    await wrapper.setProps({
      show: true,
      options,
      blacklist: { group_ids: [7], account_ids: [] }
    })
    expect(checkbox(groupCheckboxes(wrapper)[0]).checked).toBe(true)

    await wrapper.setProps({ show: false })
    await wrapper.setProps({
      show: true,
      options: null,
      blacklist: { group_ids: [], account_ids: [102] }
    })
    expect(wrapper.text()).toContain('operationsConsole.loading')

    await wrapper.setProps({ options })
    expect(checkbox(groupCheckboxes(wrapper)[0]).checked).toBe(false)
    expect(checkbox(accountCheckboxes(wrapper)[1]).checked).toBe(true)
    wrapper.unmount()
  })
})
