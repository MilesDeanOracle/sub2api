<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type {
  AccountMaintenanceBlacklist,
  AccountMaintenanceBlacklistAccount,
  AccountMaintenanceBlacklistGroup,
  AccountMaintenanceBlacklistOptions
} from '@/api/admin/accountMaintenance'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  show: boolean
  blacklist: AccountMaintenanceBlacklist
  options: AccountMaintenanceBlacklistOptions | null
  loading: boolean
  error: string
  saving: boolean
}>()

const emit = defineEmits<{
  close: []
  retry: []
  save: [payload: AccountMaintenanceBlacklist]
}>()

const { t } = useI18n()

// The draft is re-seeded from the saved blacklist every time the dialog opens.
const selectedGroupIds = ref<Set<number>>(new Set())
const selectedAccountIds = ref<Set<number>>(new Set())
const search = ref('')
const collapsedGroupIds = ref<Set<number>>(new Set())
const ungroupedCollapsed = ref(false)

function resetDraft() {
  selectedGroupIds.value = new Set(props.blacklist?.group_ids ?? [])
  selectedAccountIds.value = new Set(props.blacklist?.account_ids ?? [])
  search.value = ''
  collapsedGroupIds.value = new Set()
  ungroupedCollapsed.value = false
}

watch(
  () => [props.show, props.options] as const,
  (current, previous) => {
    if (!current[0]) return
    // Re-seed when the dialog opens and again once this open's options have arrived,
    // so the draft starts from the blacklist loaded for this open.
    if (!previous?.[0] || (!previous[1] && current[1])) resetDraft()
  },
  { immediate: true }
)

const keyword = computed(() => search.value.trim().replace(/^#/, '').toLowerCase())

const groups = computed(() => props.options?.groups ?? [])
const ungroupedAccounts = computed(() => props.options?.ungrouped_accounts ?? [])

function accountMatches(account: AccountMaintenanceBlacklistAccount) {
  if (!keyword.value) return true
  return account.name.toLowerCase().includes(keyword.value) || String(account.id).includes(keyword.value)
}

const visibleGroups = computed<AccountMaintenanceBlacklistGroup[]>(() => {
  if (!keyword.value) return groups.value
  const result: AccountMaintenanceBlacklistGroup[] = []
  for (const group of groups.value) {
    if (group.name.toLowerCase().includes(keyword.value)) {
      result.push(group)
      continue
    }
    const accounts = group.accounts.filter(accountMatches)
    if (accounts.length > 0) result.push({ ...group, accounts })
  }
  return result
})
const visibleUngrouped = computed(() =>
  keyword.value ? ungroupedAccounts.value.filter(accountMatches) : ungroupedAccounts.value
)
const isEmpty = computed(() => groups.value.length === 0 && ungroupedAccounts.value.length === 0)
const canExpandAll = computed(
  () => !keyword.value && !!props.options && !props.loading && !props.error && !isEmpty.value
)

const knownGroupIds = computed(() => new Set(groups.value.map(group => group.id)))
const knownAccountIds = computed(() => {
  const ids = new Set<number>()
  for (const group of groups.value) {
    for (const account of group.accounts) ids.add(account.id)
  }
  for (const account of ungroupedAccounts.value) ids.add(account.id)
  return ids
})

type StaleEntry = { kind: 'group' | 'account'; id: number }

// Entries whose group or account no longer exists; they are dropped on save.
const staleEntries = computed<StaleEntry[]>(() => {
  if (!props.options) return []
  const entries: StaleEntry[] = []
  for (const id of selectedGroupIds.value) {
    if (!knownGroupIds.value.has(id)) entries.push({ kind: 'group', id })
  }
  for (const id of selectedAccountIds.value) {
    if (!knownAccountIds.value.has(id)) entries.push({ kind: 'account', id })
  }
  return entries.sort((a, b) => a.id - b.id)
})

const selectedCount = computed(() => selectedGroupIds.value.size + selectedAccountIds.value.size)

function isGroupSelected(groupId: number) {
  return selectedGroupIds.value.has(groupId)
}

// Some accounts of the group are blacklisted on their own while the group itself is not.
function isGroupPartial(group: AccountMaintenanceBlacklistGroup) {
  return !isGroupSelected(group.id) && group.accounts.some(account => selectedAccountIds.value.has(account.id))
}

function isCollapsed(groupId: number) {
  return !keyword.value && collapsedGroupIds.value.has(groupId)
}

const allCollapsed = computed(
  () =>
    visibleGroups.value.every(group => collapsedGroupIds.value.has(group.id)) &&
    (visibleUngrouped.value.length === 0 || ungroupedCollapsed.value)
)

function toggleGroup(group: AccountMaintenanceBlacklistGroup, checked: boolean) {
  const nextGroups = new Set(selectedGroupIds.value)
  const nextAccounts = new Set(selectedAccountIds.value)
  if (checked) nextGroups.add(group.id)
  else nextGroups.delete(group.id)
  // The group now decides for all of its accounts, so their own entries go away.
  for (const account of group.accounts) nextAccounts.delete(account.id)
  selectedGroupIds.value = nextGroups
  selectedAccountIds.value = nextAccounts
}

function toggleAccount(account: AccountMaintenanceBlacklistAccount, checked: boolean) {
  const next = new Set(selectedAccountIds.value)
  if (checked) next.add(account.id)
  else next.delete(account.id)
  selectedAccountIds.value = next
}

function toggleCollapsed(groupId: number) {
  const next = new Set(collapsedGroupIds.value)
  if (next.has(groupId)) next.delete(groupId)
  else next.add(groupId)
  collapsedGroupIds.value = next
}

function toggleExpandAll() {
  const collapse = !allCollapsed.value
  collapsedGroupIds.value = collapse ? new Set(visibleGroups.value.map(group => group.id)) : new Set()
  ungroupedCollapsed.value = collapse
}

function clearSelection() {
  selectedGroupIds.value = new Set()
  selectedAccountIds.value = new Set()
}

function submit() {
  emit('save', {
    group_ids: [...selectedGroupIds.value]
      .filter(id => !props.options || knownGroupIds.value.has(id))
      .sort((a, b) => a - b),
    account_ids: [...selectedAccountIds.value]
      .filter(id => !props.options || knownAccountIds.value.has(id))
      .sort((a, b) => a - b)
  })
}
</script>

<template>
  <BaseDialog
    :show="show"
    :title="t('operationsConsole.accountMaintenanceBlacklistTitle')"
    width="wide"
    :close-on-click-outside="false"
    @close="emit('close')"
  >
    <div>
      <!--
        The dialog body is the single scroll area. This block sticks to its top so the
        hint, search and count stay in place however long the list gets. It bleeds over
        the body padding on every side (its ::before covers the top strip), so list rows
        never show around it while scrolling.
      -->
      <div
        class="sticky top-0 z-10 -mx-4 space-y-3 bg-white px-4 pb-3 before:absolute before:inset-x-0 before:-top-3 before:h-3 before:bg-inherit dark:bg-dark-800 sm:-mx-6 sm:px-6 sm:before:-top-4 sm:before:h-4"
      >
        <p class="text-xs leading-5 text-slate-500 dark:text-dark-300">
          {{ t('operationsConsole.accountMaintenanceBlacklistHint') }}
        </p>

        <div class="flex flex-wrap items-center justify-between gap-2">
          <SearchInput
            v-model="search"
            class="min-w-56 flex-1"
            :placeholder="t('operationsConsole.accountMaintenanceBlacklistSearchPlaceholder')"
            :debounce-ms="0"
          />
          <button
            v-if="canExpandAll"
            type="button"
            class="text-xs font-medium text-primary-600 hover:underline disabled:cursor-not-allowed disabled:opacity-60 dark:text-primary-300"
            :disabled="saving"
            @click="toggleExpandAll"
          >
            {{ t(allCollapsed ? 'operationsConsole.accountMaintenanceBlacklistExpandAll' : 'operationsConsole.accountMaintenanceBlacklistCollapseAll') }}
          </button>
        </div>

        <p
          data-testid="account-maintenance-blacklist-summary"
          class="text-xs text-slate-600 dark:text-dark-300"
        >
          {{ t('operationsConsole.accountMaintenanceBlacklistCount', { groups: selectedGroupIds.size, accounts: selectedAccountIds.size }) }}
        </p>

        <div
          v-if="staleEntries.length > 0"
          data-testid="account-maintenance-blacklist-stale"
          class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-300"
        >
          <p>{{ t('operationsConsole.accountMaintenanceBlacklistStale') }}</p>
          <div class="mt-1.5 flex flex-wrap gap-1.5">
            <span
              v-for="entry in staleEntries"
              :key="`${entry.kind}-${entry.id}`"
              class="rounded-md bg-amber-100 px-1.5 py-0.5 dark:bg-amber-900/40"
            >
              {{ t(entry.kind === 'group' ? 'operationsConsole.accountMaintenanceBlacklistStaleGroup' : 'operationsConsole.accountMaintenanceBlacklistStaleAccount', { id: entry.id }) }}
            </span>
          </div>
        </div>
      </div>

      <div
        data-testid="account-maintenance-blacklist-list"
        class="divide-y divide-slate-100 overflow-hidden rounded-xl border border-slate-200 dark:divide-dark-700 dark:border-dark-700"
      >
        <div v-if="error" class="px-3 py-8 text-center text-sm text-red-700 dark:text-red-300">
          {{ error }}
          <button
            type="button"
            data-testid="account-maintenance-blacklist-retry"
            class="ml-2 underline"
            @click="emit('retry')"
          >
            {{ t('operationsConsole.retry') }}
          </button>
        </div>
        <div v-else-if="loading || !options" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
          {{ t('operationsConsole.loading') }}
        </div>
        <div v-else-if="isEmpty" class="py-10 text-center text-sm text-slate-500 dark:text-dark-300">
          {{ t('operationsConsole.accountMaintenanceBlacklistEmpty') }}
        </div>
        <div
          v-else-if="visibleGroups.length === 0 && visibleUngrouped.length === 0"
          class="py-10 text-center text-sm text-slate-500 dark:text-dark-300"
        >
          {{ t('operationsConsole.accountMaintenanceBlacklistNoMatch') }}
        </div>
        <template v-else>
          <section
            v-for="group in visibleGroups"
            :key="group.id"
            data-testid="account-maintenance-blacklist-group-section"
          >
            <div class="flex items-center gap-2 px-3 py-2">
              <input
                type="checkbox"
                data-testid="account-maintenance-blacklist-group"
                class="h-4 w-4 shrink-0 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                :checked="isGroupSelected(group.id)"
                :indeterminate="isGroupPartial(group)"
                :aria-label="t('operationsConsole.accountMaintenanceBlacklistSelectGroup', { name: group.name })"
                @change="toggleGroup(group, ($event.target as HTMLInputElement).checked)"
              />
              <button
                v-if="group.accounts.length > 0"
                type="button"
                class="rounded p-0.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-700 dark:hover:text-slate-200"
                :aria-label="t('operationsConsole.accountMaintenanceBlacklistToggleGroup', { name: group.name })"
                :aria-expanded="!isCollapsed(group.id)"
                @click="toggleCollapsed(group.id)"
              >
                <Icon :name="isCollapsed(group.id) ? 'chevronRight' : 'chevronDown'" size="xs" />
              </button>
              <span v-else class="w-4 shrink-0"></span>
              <span class="min-w-0 flex-1 truncate text-sm font-medium text-slate-900 dark:text-white">{{ group.name }}</span>
              <span class="shrink-0 text-xs tabular-nums text-slate-400">
                {{ t('operationsConsole.accountMaintenanceBlacklistGroupAccounts', { count: group.accounts.length }) }}
              </span>
            </div>
            <div v-if="group.accounts.length > 0 && !isCollapsed(group.id)" class="pb-1">
              <label
                v-for="account in group.accounts"
                :key="account.id"
                data-testid="account-maintenance-blacklist-account-row"
                class="flex cursor-pointer items-center gap-2 py-1.5 pl-9 pr-3 transition-colors hover:bg-slate-50 dark:hover:bg-dark-700"
                :class="{ 'cursor-default': isGroupSelected(group.id) }"
              >
                <input
                  type="checkbox"
                  data-testid="account-maintenance-blacklist-account"
                  class="h-4 w-4 shrink-0 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                  :checked="isGroupSelected(group.id) || selectedAccountIds.has(account.id)"
                  :disabled="isGroupSelected(group.id)"
                  @change="toggleAccount(account, ($event.target as HTMLInputElement).checked)"
                />
                <PlatformIcon :platform="account.platform" size="sm" class="text-slate-500 dark:text-dark-300" />
                <span class="min-w-0 flex-1 truncate text-sm text-slate-700 dark:text-slate-200">{{ account.name }}</span>
                <span class="shrink-0 text-xs tabular-nums text-slate-400">#{{ account.id }}</span>
              </label>
            </div>
          </section>

          <section v-if="visibleUngrouped.length > 0" data-testid="account-maintenance-blacklist-ungrouped-section">
            <div class="flex items-center gap-2 px-3 py-2">
              <span class="w-4 shrink-0"></span>
              <button
                v-if="!keyword"
                type="button"
                class="rounded p-0.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-700 dark:hover:text-slate-200"
                :aria-label="t('operationsConsole.accountMaintenanceBlacklistToggleUngrouped')"
                :aria-expanded="!ungroupedCollapsed"
                @click="ungroupedCollapsed = !ungroupedCollapsed"
              >
                <Icon :name="ungroupedCollapsed ? 'chevronRight' : 'chevronDown'" size="xs" />
              </button>
              <span v-else class="w-4 shrink-0"></span>
              <span class="min-w-0 flex-1 truncate text-sm font-medium text-slate-900 dark:text-white">
                {{ t('operationsConsole.ungrouped') }}
              </span>
              <span class="shrink-0 text-xs text-slate-400">
                {{ t('operationsConsole.accountMaintenanceBlacklistUngroupedHint') }}
              </span>
            </div>
            <div v-if="!ungroupedCollapsed || keyword" class="pb-1">
              <label
                v-for="account in visibleUngrouped"
                :key="account.id"
                data-testid="account-maintenance-blacklist-account-row"
                class="flex cursor-pointer items-center gap-2 py-1.5 pl-9 pr-3 transition-colors hover:bg-slate-50 dark:hover:bg-dark-700"
              >
                <input
                  type="checkbox"
                  data-testid="account-maintenance-blacklist-account"
                  class="h-4 w-4 shrink-0 rounded border-slate-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                  :checked="selectedAccountIds.has(account.id)"
                  @change="toggleAccount(account, ($event.target as HTMLInputElement).checked)"
                />
                <PlatformIcon :platform="account.platform" size="sm" class="text-slate-500 dark:text-dark-300" />
                <span class="min-w-0 flex-1 truncate text-sm text-slate-700 dark:text-slate-200">{{ account.name }}</span>
                <span class="shrink-0 text-xs tabular-nums text-slate-400">#{{ account.id }}</span>
              </label>
            </div>
          </section>
        </template>
      </div>
    </div>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-2">
        <button
          type="button"
          data-testid="account-maintenance-blacklist-clear"
          class="inline-flex h-8 items-center rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
          :disabled="saving || selectedCount === 0"
          @click="clearSelection"
        >
          {{ t('operationsConsole.accountMaintenanceBlacklistClear') }}
        </button>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="inline-flex h-8 items-center rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:bg-dark-800"
            :disabled="saving"
            @click="emit('close')"
          >
            {{ t('operationsConsole.cancel') }}
          </button>
          <button
            type="button"
            data-testid="account-maintenance-blacklist-save"
            class="inline-flex h-8 items-center rounded-lg bg-primary-600 px-3 text-xs font-medium text-white transition-colors hover:bg-primary-700 disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="saving || loading || !!error"
            @click="submit"
          >
            {{ saving ? t('operationsConsole.loading') : t('operationsConsole.save') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>
