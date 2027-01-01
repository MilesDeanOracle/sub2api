<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getFundGroups, updateFundGroup, type FundAccount, type FundGroup } from '@/api/admin/operations'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import FundReminderDialog from './FundReminderDialog.vue'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const app = useAppStore()
const groups = ref<FundGroup[]>([])
const showSettings = ref(false)
const expanded = ref(new Set<string>())
const search = ref('')
const loading = ref(false)
const loadFailed = ref(false)
const saving = ref(false)
const editing = ref('')
const alias = ref('')
const aliasInputs = ref<HTMLInputElement[]>([])
const controller = new AbortController()
const totalAccounts = computed(() => groups.value.reduce((sum, group) => sum + group.accounts.length, 0))
const represented = computed(() => groups.value.filter(group => group.representative_id > 0).length)

const visibleGroups = computed(() => {
  const term = search.value.trim().toLowerCase()
  if (!term) return groups.value
  // Keep every account in a matching group visible for comparison.
  return groups.value.filter(group =>
    group.base_url.toLowerCase().includes(term) || group.alias.toLowerCase().includes(term)
    || group.accounts.some(account => account.name.toLowerCase().includes(term))
  )
})

function toggleGroup(baseURL: string) {
  if (expanded.value.has(baseURL)) expanded.value.delete(baseURL)
  else expanded.value.add(baseURL)
}

async function refresh() {
  loading.value = true
  loadFailed.value = false
  try {
    groups.value = await getFundGroups(controller.signal)
  } catch {
    if (!controller.signal.aborted) loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function editAlias(group: FundGroup) {
  editing.value = group.base_url
  alias.value = group.alias
  await nextTick()
  aliasInputs.value[0]?.focus()
}

async function save(group: FundGroup, representative?: FundAccount) {
  if (saving.value) return
  saving.value = true
  try {
    if (representative) {
      await updateFundGroup(group.base_url, representative.id, { representative: true })
      group.representative_id = representative.id
      app.showSuccess(t('operations.funds.selectedAccount', { name: representative.name }))
    } else {
      const account = group.accounts[0]
      if (!account) return
      const name = alias.value.trim()
      await updateFundGroup(group.base_url, account.id, { alias: name })
      group.alias = name
      editing.value = ''
      app.showSuccess(t('operations.funds.aliasSaved'))
    }
  } catch {
    app.showError(t('operations.funds.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(refresh)
onBeforeUnmount(() => controller.abort())
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-3">
      <div class="mr-auto flex w-full flex-wrap items-center gap-3 text-sm text-slate-600 dark:text-slate-300 md:w-auto">
        <span>{{ t('operations.funds.summary', { sites: groups.length, accounts: totalAccounts }) }}</span>
        <span class="rounded-full bg-primary-50 px-2.5 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">
          {{ t('operations.funds.selected', { count: represented, total: groups.length }) }}
        </span>
      </div>
      <label class="relative min-w-0 flex-1 md:w-72 md:flex-none">
        <Icon name="search" size="sm" class="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
        <input v-model="search" class="input py-2 pl-9 text-sm" type="search" :disabled="!!editing"
          :placeholder="t('operations.funds.search')" :aria-label="t('operations.funds.search')" />
      </label>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading || saving || !!editing" @click="refresh">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />{{ t('common.refresh') }}
      </button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading || saving || !!editing || loadFailed" @click="showSettings = true">
        <Icon name="cog" size="sm" />{{ t('common.settings') }}
      </button>
    </div>
    <FundReminderDialog v-if="showSettings" :groups="groups" @close="showSettings = false" />

    <div v-if="loading" class="flex justify-center py-16"><LoadingSpinner /></div>
    <p v-else-if="loadFailed" role="alert" class="py-12 text-center text-sm text-red-500">{{ t('operations.funds.loadFailed') }}</p>
    <p v-else-if="!visibleGroups.length" class="py-12 text-center text-sm text-slate-500">
      {{ t(groups.length ? 'operations.funds.noMatch' : 'operations.funds.empty') }}
    </p>
    <template v-else>
      <section v-for="group in visibleGroups" :key="group.base_url"
        class="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm dark:border-dark-700 dark:bg-dark-900">
        <header class="flex flex-wrap items-center gap-x-3 gap-y-2 px-5 py-4">
          <h3 class="min-w-0 flex-1 basis-64">
            <button type="button" class="flex w-full items-center gap-2 rounded-md text-left focus-visible:ring-2 focus-visible:ring-primary-500"
              :aria-expanded="expanded.has(group.base_url)" @click="toggleGroup(group.base_url)">
              <Icon name="chevronRight" size="sm" class="shrink-0 text-slate-400 transition-transform"
                :class="{ 'rotate-90': expanded.has(group.base_url) }" />
              <span class="flex min-w-0 flex-wrap items-center gap-2">
                <span class="min-w-0 break-all">
                  <span class="block text-sm font-semibold text-slate-900 dark:text-slate-100">{{ group.alias || group.base_url }}</span>
                  <span v-if="group.alias" class="mt-0.5 block font-mono text-xs text-slate-500 dark:text-slate-400">{{ group.base_url }}</span>
                </span>
                <span class="whitespace-nowrap rounded-md bg-slate-100 px-2 py-1 text-xs text-slate-600 dark:bg-dark-700 dark:text-slate-300">
                  {{ t('operations.funds.count', { count: group.accounts.length }) }}
                </span>
                <span class="whitespace-nowrap rounded-md px-2 py-1 text-xs font-medium"
                  :class="group.representative_id > 0
                    ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                    : 'bg-slate-100 text-slate-500 dark:bg-dark-700 dark:text-slate-400'">
                  {{ t('operations.funds.representativeCount', { count: group.representative_id > 0 ? 1 : 0 }) }}
                </span>
              </span>
            </button>
          </h3>
          <form v-if="editing === group.base_url" class="ml-auto flex max-w-full flex-wrap items-center gap-2"
            @submit.prevent="save(group)" @keydown.esc="!saving && (editing = '')">
            <input ref="aliasInputs" v-model="alias" maxlength="100" class="input w-48 py-1.5 text-sm"
              :aria-label="t('operations.alias')" :placeholder="t('operations.funds.aliasHint')" :disabled="saving" />
            <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">{{ t('common.save') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="editing = ''">{{ t('common.cancel') }}</button>
          </form>
          <button v-else type="button" class="btn btn-ghost btn-sm ml-auto" :disabled="saving || !!editing" @click="editAlias(group)">
            <Icon name="edit" size="xs" />{{ t(group.alias ? 'operations.funds.editAlias' : 'operations.funds.setAlias') }}
          </button>
        </header>
        <div v-if="expanded.has(group.base_url)" class="overflow-x-auto">
          <table class="w-full min-w-[650px] table-fixed text-left text-sm" :aria-label="group.alias || group.base_url">
            <thead class="bg-slate-50 text-xs text-slate-500 dark:bg-dark-800 dark:text-slate-400">
              <tr>
                <th scope="col" class="w-[28%] px-5 py-2.5 font-medium">{{ t('common.name') }}</th>
                <th scope="col" class="w-28 px-3 py-2.5 font-medium">{{ t('operations.funds.rate') }}</th>
                <th scope="col" class="w-28 px-3 py-2.5 font-medium">{{ t('operations.funds.scheduling') }}</th>
                <th scope="col" class="px-3 py-2.5 font-medium">{{ t('operations.funds.groups') }}</th>
                <th scope="col" class="w-36 px-5 py-2.5 text-right font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-dark-700">
              <tr v-for="account in group.accounts" :key="account.id" class="text-slate-700 dark:text-slate-200">
                <td class="break-all px-5 py-3 font-medium">
                  {{ account.name }}
                  <span v-if="!account.can_represent" class="block text-xs font-normal text-amber-600 dark:text-amber-400">{{ t('operations.funds.missingKey') }}</span>
                </td>
                <td class="px-3 py-3 font-mono tabular-nums">{{ account.upstream_rate == null ? '—' : Number(account.upstream_rate.toPrecision(12)) + '×' }}</td>
                <td class="px-3 py-3">
                  <span class="inline-flex items-center gap-1.5 text-xs">
                    <span class="h-1.5 w-1.5 rounded-full" :class="account.schedulable ? 'bg-emerald-500' : 'bg-slate-400'"></span>
                    {{ t(account.schedulable ? 'common.enabled' : 'common.disabled') }}
                  </span>
                </td>
                <td class="px-3 py-3">
                  <div v-if="account.groups.length" class="flex flex-wrap gap-1">
                    <span v-for="name in account.groups" :key="name" class="break-all rounded bg-slate-100 px-2 py-1 text-xs dark:bg-dark-700">{{ name }}</span>
                  </div>
                  <span v-else>—</span>
                </td>
                <td class="px-5 py-3 text-right">
                  <span v-if="account.id === group.representative_id" class="inline-flex items-center gap-1 text-xs font-medium text-emerald-700 dark:text-emerald-400">
                    <Icon name="check" size="sm" />{{ t('operations.funds.representative') }}
                  </span>
                  <button v-else type="button" class="btn btn-secondary btn-sm text-primary-600 dark:text-primary-300"
                    :disabled="!account.can_represent || saving || !!editing" @click="save(group, account)">
                    {{ t('operations.funds.select') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>
