<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import Toggle from '@/components/common/Toggle.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import AffiliateRebateSimulationDrawer from './AffiliateRebateSimulationDrawer.vue'
import {
  operationsApi,
  type AffiliateRebateConversionLog,
  type AffiliateRebateConversionRule,
  type AffiliateRebateUserSummary,
} from '@/api/admin/operationsConsole'

type Tab = 'rules' | 'logs'
type UserSummary = AffiliateRebateUserSummary

interface RuleDialogState {
  show: boolean
  editing: AffiliateRebateConversionRule | null
  userQuery: string
  users: UserSummary[]
  searching: boolean
  selectedUser: UserSummary | null
  enabled: boolean
  conversionPercent: string
  probabilityPercent: string
  thresholdAmount: string
  submitting: boolean
  error: string
}

const { t } = useI18n()
const appStore = useAppStore()

const activeTab = ref<Tab>('rules')

// -------------------- Rules --------------------
const rules = ref<AffiliateRebateConversionRule[]>([])
const rulesLoading = ref(false)
const rulesTotal = ref(0)
const rulesPage = ref(1)
const rulesPageSize = 20
const rulesSearch = ref('')
const rulesTotalPages = computed(() => Math.max(1, Math.ceil(rulesTotal.value / rulesPageSize)))
const savingUsers = ref(new Set<number>())
let rulesRequest = 0

async function loadRules(page = rulesPage.value) {
  const request = ++rulesRequest
  rulesLoading.value = true
  try {
    const res = await operationsApi.affiliateRebateRules({
      page,
      page_size: rulesPageSize,
      search: rulesSearch.value.trim(),
    })
    if (request !== rulesRequest) return
    rules.value = res.items || []
    rulesTotal.value = res.total || 0
    rulesPage.value = res.page || page
  } catch (err) {
    if (request === rulesRequest) {
      appStore.showError(extractApiErrorMessage(err, t('operationsConsole.affiliateRebateLoadFailed')))
    }
  } finally {
    if (request === rulesRequest) rulesLoading.value = false
  }
}

function searchRules() {
  void loadRules(1)
}

function changeRulesPage(page: number) {
  if (page < 1 || page > rulesTotalPages.value || page === rulesPage.value) return
  void loadRules(page)
}

async function toggleRule(rule: AffiliateRebateConversionRule) {
  if (savingUsers.value.has(rule.user_id)) return
  savingUsers.value.add(rule.user_id)
  try {
    const saved = await operationsApi.saveAffiliateRebateRule(rule.user_id, {
      enabled: !rule.enabled,
      conversion_percent: rule.conversion_percent,
      probability_percent: rule.probability_percent,
      threshold_amount: rule.threshold_amount,
    })
    rule.enabled = saved.enabled
    rule.conversion_percent = saved.conversion_percent
    rule.probability_percent = saved.probability_percent
    rule.threshold_amount = saved.threshold_amount
    rule.updated_at = saved.updated_at
    appStore.showSuccess(t('operationsConsole.affiliateRebateSaved'))
  } catch (err) {
    appStore.showError(extractApiErrorMessage(err, t('operationsConsole.affiliateRebateSaveFailed')))
  } finally {
    savingUsers.value.delete(rule.user_id)
  }
}

const ruleDialog = reactive<RuleDialogState>({
  show: false,
  editing: null,
  userQuery: '',
  users: [],
  searching: false,
  selectedUser: null,
  enabled: true,
  conversionPercent: '10',
  probabilityPercent: '100',
  thresholdAmount: '10',
  submitting: false,
  error: '',
})
let userSearchSeq = 0

function resetRuleDialog() {
  userSearchSeq++
  ruleDialog.editing = null
  ruleDialog.userQuery = ''
  ruleDialog.users = []
  ruleDialog.searching = false
  ruleDialog.selectedUser = null
  ruleDialog.enabled = true
  ruleDialog.conversionPercent = '10'
  ruleDialog.probabilityPercent = '100'
  ruleDialog.thresholdAmount = '10'
  ruleDialog.submitting = false
  ruleDialog.error = ''
}

function openAddRule() {
  resetRuleDialog()
  ruleDialog.show = true
}

function openEditRule(rule: AffiliateRebateConversionRule) {
  resetRuleDialog()
  ruleDialog.editing = rule
  ruleDialog.selectedUser = {
    id: rule.user_id,
    email: rule.email || '',
    username: rule.username || '',
  }
  ruleDialog.enabled = rule.enabled
  ruleDialog.conversionPercent = String(rule.conversion_percent)
  ruleDialog.probabilityPercent = String(rule.probability_percent)
  ruleDialog.thresholdAmount = String(rule.threshold_amount)
  ruleDialog.show = true
}

function closeRuleDialog() {
  if (ruleDialog.submitting) return
  ruleDialog.show = false
}

async function searchUsers(query: string) {
  const keyword = query.trim()
  if (!keyword) {
    ruleDialog.users = []
    return
  }
  const seq = ++userSearchSeq
  ruleDialog.searching = true
  try {
    const result = await operationsApi.lookupAffiliateRebateUsers(keyword)
    if (seq !== userSearchSeq) return
    ruleDialog.users = result || []
  } catch (err) {
    if (seq === userSearchSeq) {
      appStore.showError(extractApiErrorMessage(err, t('operationsConsole.affiliateRebateUserLookupFailed')))
    }
  } finally {
    if (seq === userSearchSeq) ruleDialog.searching = false
  }
}

function selectRuleUser(user: UserSummary) {
  ruleDialog.selectedUser = user
  ruleDialog.users = []
  ruleDialog.userQuery = ''
  ruleDialog.error = ''
}

function clearSelectedUser() {
  if (ruleDialog.editing) return
  ruleDialog.selectedUser = null
}

function parsePercentInput(raw: string): number | null {
  const value = raw.trim()
  if (!/^\d+(\.\d{1,2})?$/.test(value)) return null
  const parsed = Number(value)
  if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100) return null
  return parsed
}

function parseThresholdInput(raw: string): number | null {
  const value = raw.trim()
  if (!/^\d+(\.\d{1,2})?$/.test(value)) return null
  const parsed = Number(value)
  if (!Number.isFinite(parsed) || parsed <= 0) return null
  return parsed
}

const selectedUserAlreadyHasRule = computed(() => {
  if (ruleDialog.editing || !ruleDialog.selectedUser) return false
  return rules.value.some(rule => rule.user_id === ruleDialog.selectedUser?.id)
})

async function submitRuleDialog() {
  if (ruleDialog.submitting) return
  if (!ruleDialog.selectedUser) {
    ruleDialog.error = t('operationsConsole.affiliateRebateUserRequired')
    return
  }
  const conversionPercent = parsePercentInput(ruleDialog.conversionPercent)
  const probabilityPercent = parsePercentInput(ruleDialog.probabilityPercent)
  if (conversionPercent === null || probabilityPercent === null) {
    ruleDialog.error = t('operationsConsole.affiliateRebatePercentInvalid')
    return
  }
  const thresholdAmount = parseThresholdInput(ruleDialog.thresholdAmount)
  if (thresholdAmount === null) {
    ruleDialog.error = t('operationsConsole.affiliateRebateThresholdInvalid')
    return
  }
  ruleDialog.error = ''
  ruleDialog.submitting = true
  const userID = ruleDialog.editing ? ruleDialog.editing.user_id : ruleDialog.selectedUser.id
  const editing = ruleDialog.editing !== null
  try {
    await operationsApi.saveAffiliateRebateRule(userID, {
      enabled: ruleDialog.enabled,
      conversion_percent: conversionPercent,
      probability_percent: probabilityPercent,
      threshold_amount: thresholdAmount,
    })
    appStore.showSuccess(t('operationsConsole.affiliateRebateSaved'))
    ruleDialog.show = false
    await loadRules(editing ? rulesPage.value : 1)
  } catch (err) {
    ruleDialog.error = extractApiErrorMessage(err, t('operationsConsole.affiliateRebateSaveFailed'))
  } finally {
    ruleDialog.submitting = false
  }
}

const deleteTarget = ref<AffiliateRebateConversionRule | null>(null)
const deleteMessage = computed(() => {
  const target = deleteTarget.value
  if (!target) return ''
  return t('operationsConsole.affiliateRebateDeleteConfirm', { user: target.email || `#${target.user_id}` })
})

function askDeleteRule(rule: AffiliateRebateConversionRule) {
  deleteTarget.value = rule
}

async function confirmDeleteRule() {
  const target = deleteTarget.value
  deleteTarget.value = null
  if (!target) return
  try {
    await operationsApi.deleteAffiliateRebateRule(target.user_id)
    appStore.showSuccess(t('operationsConsole.affiliateRebateDeleted'))
    const nextPage = rules.value.length === 1 && rulesPage.value > 1 ? rulesPage.value - 1 : rulesPage.value
    await loadRules(nextPage)
  } catch (err) {
    appStore.showError(extractApiErrorMessage(err, t('operationsConsole.affiliateRebateDeleteFailed')))
  }
}

// -------------------- Simulation --------------------
const simulationOpen = ref(false)
const simulationInitialRule = ref<AffiliateRebateConversionRule | null>(null)

function openSimulation(rule: AffiliateRebateConversionRule | null = null) {
  simulationInitialRule.value = rule
  simulationOpen.value = true
}

function closeSimulation() {
  simulationOpen.value = false
}

// -------------------- Logs --------------------
const logs = ref<AffiliateRebateConversionLog[]>([])
const logsLoading = ref(false)
const logsLoaded = ref(false)
const logsTotal = ref(0)
const logsPage = ref(1)
const logsPageSize = 20
const logsTotalPages = computed(() => Math.max(1, Math.ceil(logsTotal.value / logsPageSize)))
const logFilters = reactive({
  search: '',
  source_type: '',
  inviter_user_id: '',
  start_at: '',
  end_at: '',
})
let logsRequest = 0

function browserTimezone(): string | undefined {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || undefined
  } catch {
    return undefined
  }
}

async function loadLogs(page = logsPage.value) {
  let inviterUserID: number | undefined
  if (logFilters.inviter_user_id.trim() !== '') {
    const parsed = Number(logFilters.inviter_user_id.trim())
    if (!Number.isInteger(parsed) || parsed <= 0) {
      appStore.showError(t('operationsConsole.affiliateRebateInviterInvalid'))
      return
    }
    inviterUserID = parsed
  }
  const request = ++logsRequest
  logsLoading.value = true
  try {
    const res = await operationsApi.affiliateRebateLogs({
      page,
      page_size: logsPageSize,
      search: logFilters.search.trim() || undefined,
      source_type: logFilters.source_type || undefined,
      inviter_user_id: inviterUserID,
      start_at: logFilters.start_at || undefined,
      end_at: logFilters.end_at || undefined,
      timezone: browserTimezone(),
    })
    if (request !== logsRequest) return
    logs.value = res.items || []
    logsTotal.value = res.total || 0
    logsPage.value = res.page || page
    logsLoaded.value = true
  } catch (err) {
    if (request === logsRequest) {
      appStore.showError(extractApiErrorMessage(err, t('operationsConsole.affiliateRebateLogsLoadFailed')))
    }
  } finally {
    if (request === logsRequest) logsLoading.value = false
  }
}

function searchLogs() {
  void loadLogs(1)
}

function resetLogFilters() {
  logFilters.search = ''
  logFilters.source_type = ''
  logFilters.inviter_user_id = ''
  logFilters.start_at = ''
  logFilters.end_at = ''
  void loadLogs(1)
}

function changeLogsPage(page: number) {
  if (page < 1 || page > logsTotalPages.value || page === logsPage.value) return
  void loadLogs(page)
}

function selectTab(tab: Tab) {
  activeTab.value = tab
  if (tab === 'logs' && !logsLoaded.value) void loadLogs(1)
}

// -------------------- Display helpers --------------------
function displayPercent(value: number): string {
  const rounded = Math.round(Number(value) * 100) / 100
  return `${rounded}%`
}

function displayAmount(value: number): string {
  const rounded = Math.round(Number(value) * 1e8) / 1e8
  return rounded.toString()
}

function displayMoney(value: number): string {
  return `$${displayAmount(value)}`
}

function displayTime(value: string): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

function sourceLabel(source: string): string {
  switch (source) {
    case 'payment_order':
      return t('operationsConsole.affiliateRebateSourcePaymentOrder')
    case 'redeem_code':
      return t('operationsConsole.affiliateRebateSourceRedeemCode')
    case 'admin_balance':
      return t('operationsConsole.affiliateRebateSourceAdminBalance')
    default:
      return source
  }
}

function sourceReference(row: AffiliateRebateConversionLog): string {
  if (row.source_order_id != null) return `#${row.source_order_id}`
  if (row.source_ref_id != null) return `#${row.source_ref_id}`
  return '-'
}

onMounted(() => {
  void loadRules(1)
})
</script>

<template>
  <section>
    <div class="mb-4 space-y-1 text-xs text-slate-500 dark:text-dark-300">
      <p>{{ t('operationsConsole.affiliateRebateRuleHint') }}</p>
    </div>

    <div role="tablist" :aria-label="t('operationsConsole.affiliateRebate')" class="mb-4 flex gap-6 border-b border-slate-200 dark:border-dark-700">
      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'rules'"
        :class="activeTab === 'rules' ? 'border-primary-500 font-medium text-primary-700 dark:text-primary-300' : 'border-transparent text-slate-500 hover:text-slate-700 dark:hover:text-slate-300'"
        class="-mb-px border-b-2 px-1 pb-2 text-sm transition-colors"
        data-testid="affiliate-rebate-rules-tab"
        @click="selectTab('rules')"
      >{{ t('operationsConsole.affiliateRebateRulesTab') }}</button>
      <button
        type="button"
        role="tab"
        :aria-selected="activeTab === 'logs'"
        :class="activeTab === 'logs' ? 'border-primary-500 font-medium text-primary-700 dark:text-primary-300' : 'border-transparent text-slate-500 hover:text-slate-700 dark:hover:text-slate-300'"
        class="-mb-px border-b-2 px-1 pb-2 text-sm transition-colors"
        data-testid="affiliate-rebate-logs-tab"
        @click="selectTab('logs')"
      >{{ t('operationsConsole.affiliateRebateLogsTab') }}</button>
    </div>

    <!-- Rules tab -->
    <div v-if="activeTab === 'rules'" role="tabpanel">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <form class="flex flex-wrap items-center gap-2" @submit.prevent="searchRules">
          <div class="w-64 max-w-full">
            <SearchInput
              v-model="rulesSearch"
              :placeholder="t('operationsConsole.affiliateRebateSearchPlaceholder')"
              :debounce-ms="300"
              @search="searchRules"
            />
          </div>
          <Button type="submit" size="sm" class="h-8">{{ t('operationsConsole.affiliateRebateQuery') }}</Button>
        </form>
        <div class="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" class="h-8" data-testid="affiliate-rebate-simulate" @click="openSimulation()">
            <Icon name="beaker" size="sm" />{{ t('operationsConsole.affiliateRebateSimulate') }}
          </Button>
          <Button type="button" size="sm" class="h-8" data-testid="affiliate-rebate-add-rule" @click="openAddRule">
            <Icon name="plus" size="sm" />{{ t('operationsConsole.affiliateRebateAddRule') }}
          </Button>
        </div>
      </div>

      <div class="overflow-x-auto rounded-2xl bg-white shadow-sm dark:bg-dark-900">
        <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
          <thead class="bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
            <tr>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateUser') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateEnabled') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateConversionPercent') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateProbabilityPercent') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateThresholdAmount') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateRebateRate') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateUpdatedAt') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateActions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
            <tr v-if="rulesLoading && !rules.length">
              <td colspan="8" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.loading') }}</td>
            </tr>
            <tr v-else-if="!rules.length">
              <td colspan="8" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.affiliateRebateEmpty') }}</td>
            </tr>
            <tr v-for="rule in rules" :key="rule.user_id" data-testid="affiliate-rebate-rule-row">
              <td class="px-4 py-3">
                <div class="font-medium">{{ rule.email || '-' }}</div>
                <div class="text-xs text-slate-500 dark:text-dark-400">{{ rule.username || '-' }} · #{{ rule.user_id }}</div>
              </td>
              <td class="px-4 py-3">
                <div class="flex items-center gap-2">
                  <Toggle
                    :model-value="rule.enabled"
                    :disabled="savingUsers.has(rule.user_id)"
                    :aria-label="t('operationsConsole.affiliateRebateEnabled')"
                    @update:model-value="toggleRule(rule)"
                  />
                  <span class="text-xs" :class="rule.enabled ? 'text-emerald-700 dark:text-emerald-300' : 'text-slate-500 dark:text-dark-300'">
                    {{ t(rule.enabled ? 'operationsConsole.affiliateRebateOn' : 'operationsConsole.affiliateRebateOff') }}
                  </span>
                </div>
              </td>
              <td class="px-4 py-3 tabular-nums">{{ displayPercent(rule.conversion_percent) }}</td>
              <td class="px-4 py-3 tabular-nums">{{ displayPercent(rule.probability_percent) }}</td>
              <td class="px-4 py-3 tabular-nums" data-testid="affiliate-rebate-rule-threshold">{{ displayAmount(rule.threshold_amount) }}</td>
              <td class="px-4 py-3 tabular-nums" data-testid="affiliate-rebate-rule-rebate-rate">{{ displayPercent(rule.rebate_rate_percent) }}</td>
              <td class="px-4 py-3 text-xs tabular-nums text-slate-500 dark:text-dark-300">{{ displayTime(rule.updated_at) }}</td>
              <td class="px-4 py-3">
                <div class="flex items-center gap-3 text-sm">
                  <button type="button" class="text-primary-600 hover:underline dark:text-primary-300" data-testid="affiliate-rebate-simulate-rule" @click="openSimulation(rule)">
                    {{ t('operationsConsole.affiliateRebateSimulateRuleAction') }}
                  </button>
                  <button type="button" class="text-primary-600 hover:underline dark:text-primary-300" data-testid="affiliate-rebate-edit-rule" @click="openEditRule(rule)">
                    {{ t('common.edit') }}
                  </button>
                  <button type="button" class="text-red-600 hover:underline dark:text-red-400" data-testid="affiliate-rebate-delete-rule" @click="askDeleteRule(rule)">
                    {{ t('common.delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="mt-3 flex items-center justify-between text-xs text-slate-500 dark:text-dark-300">
        <span>{{ t('operationsConsole.affiliateRebateTotal', { total: rulesTotal }) }}</span>
        <div class="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" class="h-8" :disabled="rulesPage <= 1 || rulesLoading" @click="changeRulesPage(rulesPage - 1)">{{ t('pagination.previous') }}</Button>
          <span>{{ rulesPage }} / {{ rulesTotalPages }}</span>
          <Button type="button" variant="outline" size="sm" class="h-8" :disabled="rulesPage >= rulesTotalPages || rulesLoading" @click="changeRulesPage(rulesPage + 1)">{{ t('pagination.next') }}</Button>
        </div>
      </div>
    </div>

    <!-- Logs tab -->
    <div v-else role="tabpanel">
      <form class="mb-4 grid gap-3 md:grid-cols-2 xl:grid-cols-[minmax(0,1fr)_180px_180px_170px_170px_auto]" @submit.prevent="searchLogs">
        <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
          <span>{{ t('operationsConsole.affiliateRebateLogSearch') }}</span>
          <SearchInput v-model="logFilters.search" :placeholder="t('operationsConsole.affiliateRebateLogSearchPlaceholder')" :debounce-ms="0" />
        </label>
        <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
          <span>{{ t('operationsConsole.affiliateRebateSource') }}</span>
          <select v-model="logFilters.source_type" class="input h-10 py-0">
            <option value="">{{ t('operationsConsole.affiliateRebateAllSources') }}</option>
            <option value="payment_order">{{ sourceLabel('payment_order') }}</option>
            <option value="redeem_code">{{ sourceLabel('redeem_code') }}</option>
            <option value="admin_balance">{{ sourceLabel('admin_balance') }}</option>
          </select>
        </label>
        <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
          <span>{{ t('operationsConsole.affiliateRebateInviterUserID') }}</span>
          <Input v-model="logFilters.inviter_user_id" type="text" inputmode="numeric" :placeholder="t('operationsConsole.affiliateRebateInviterPlaceholder')" />
        </label>
        <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
          <span>{{ t('operationsConsole.affiliateRebateStartAt') }}</span>
          <Input v-model="logFilters.start_at" type="date" />
        </label>
        <label class="min-w-0 space-y-1 text-xs text-slate-500 dark:text-dark-300">
          <span>{{ t('operationsConsole.affiliateRebateEndAt') }}</span>
          <Input v-model="logFilters.end_at" type="date" />
        </label>
        <div class="flex items-end gap-2">
          <Button type="submit" data-testid="affiliate-rebate-log-query">{{ t('operationsConsole.affiliateRebateQuery') }}</Button>
          <Button type="button" variant="outline" data-testid="affiliate-rebate-log-reset" @click="resetLogFilters">{{ t('operationsConsole.affiliateRebateReset') }}</Button>
        </div>
      </form>

      <div class="overflow-x-auto rounded-2xl bg-white shadow-sm dark:bg-dark-900">
        <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
          <thead class="bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
            <tr>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateTime') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateInviter') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateInvitee') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateSource') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateOriginalBase') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateConvertedBase') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateConversionPercent') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateProbabilityPercent') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateRebateAmount') }}</th>
              <th class="whitespace-nowrap px-4 py-3 text-left font-medium">{{ t('operationsConsole.affiliateRebateLedgerID') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
            <tr v-if="logsLoading && !logs.length">
              <td colspan="10" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.loading') }}</td>
            </tr>
            <tr v-else-if="!logs.length">
              <td colspan="10" class="px-4 py-10 text-center text-slate-500 dark:text-dark-300">{{ t('operationsConsole.affiliateRebateLogsEmpty') }}</td>
            </tr>
            <tr v-for="row in logs" :key="row.id" data-testid="affiliate-rebate-log-row">
              <td class="whitespace-nowrap px-4 py-3 text-xs tabular-nums text-slate-500 dark:text-dark-300">{{ displayTime(row.created_at) }}</td>
              <td class="px-4 py-3">
                <div class="font-medium">{{ row.inviter_email || '-' }}</div>
                <div class="text-xs text-slate-500 dark:text-dark-400">{{ row.inviter_username || '-' }} · #{{ row.inviter_user_id }}</div>
              </td>
              <td class="px-4 py-3">
                <div>{{ row.invitee_email || '-' }}</div>
                <div class="text-xs text-slate-500 dark:text-dark-400">{{ row.invitee_username || '-' }}{{ row.invitee_user_id != null ? ` · #${row.invitee_user_id}` : '' }}</div>
              </td>
              <td class="px-4 py-3">
                <div>{{ sourceLabel(row.source_type) }}</div>
                <div class="text-xs text-slate-500 dark:text-dark-400">{{ sourceReference(row) }}</div>
              </td>
              <td class="px-4 py-3 tabular-nums">{{ displayAmount(row.original_base_amount) }}</td>
              <td class="px-4 py-3 tabular-nums">{{ displayAmount(row.converted_base_amount) }}</td>
              <td class="px-4 py-3 tabular-nums">{{ displayPercent(row.conversion_percent) }}</td>
              <td class="px-4 py-3 tabular-nums">{{ displayPercent(row.probability_percent) }}</td>
              <td class="px-4 py-3 tabular-nums">{{ displayMoney(row.rebate_amount) }}</td>
              <td class="px-4 py-3 font-mono text-xs tabular-nums">{{ row.ledger_id }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="mt-3 flex items-center justify-between text-xs text-slate-500 dark:text-dark-300">
        <span>{{ t('operationsConsole.affiliateRebateTotal', { total: logsTotal }) }}</span>
        <div class="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" class="h-8" :disabled="logsPage <= 1 || logsLoading" @click="changeLogsPage(logsPage - 1)">{{ t('pagination.previous') }}</Button>
          <span>{{ logsPage }} / {{ logsTotalPages }}</span>
          <Button type="button" variant="outline" size="sm" class="h-8" :disabled="logsPage >= logsTotalPages || logsLoading" @click="changeLogsPage(logsPage + 1)">{{ t('pagination.next') }}</Button>
        </div>
      </div>
    </div>

    <!-- Add/Edit rule dialog -->
    <BaseDialog :show="ruleDialog.show" :title="ruleDialog.editing ? t('operationsConsole.affiliateRebateEditRule') : t('operationsConsole.affiliateRebateAddRule')" width="normal" @close="closeRuleDialog">
      <form class="space-y-4" data-testid="affiliate-rebate-rule-form" @submit.prevent="submitRuleDialog">
        <div v-if="!ruleDialog.editing" class="space-y-2">
          <label class="input-label">{{ t('operationsConsole.affiliateRebateUser') }}</label>
          <template v-if="ruleDialog.selectedUser">
            <div class="flex items-center justify-between rounded-lg border border-slate-200 px-3 py-2 text-sm dark:border-dark-700">
              <div>
                <div class="font-medium">{{ ruleDialog.selectedUser.email }}</div>
                <div class="text-xs text-slate-500 dark:text-dark-400">{{ ruleDialog.selectedUser.username }} · #{{ ruleDialog.selectedUser.id }}</div>
              </div>
              <button type="button" class="text-xs text-primary-600 hover:underline" @click="clearSelectedUser">{{ t('operationsConsole.affiliateRebateChangeUser') }}</button>
            </div>
          </template>
          <template v-else>
            <SearchInput
              v-model="ruleDialog.userQuery"
              :placeholder="t('operationsConsole.affiliateRebateUserPlaceholder')"
              :debounce-ms="250"
              data-testid="affiliate-rebate-user-search"
              @search="searchUsers"
            />
            <p v-if="ruleDialog.searching" class="text-xs text-slate-500 dark:text-dark-300">{{ t('operationsConsole.loading') }}</p>
            <div v-else-if="ruleDialog.users.length" class="max-h-48 overflow-y-auto rounded-lg border border-slate-200 dark:border-dark-700">
              <button
                v-for="user in ruleDialog.users"
                :key="user.id"
                type="button"
                class="flex w-full items-center justify-between px-3 py-2 text-left text-sm hover:bg-slate-50 dark:hover:bg-dark-800"
                @click="selectRuleUser(user)"
              >
                <span>
                  <span class="block font-medium">{{ user.email }}</span>
                  <span class="block text-xs text-slate-500 dark:text-dark-400">{{ user.username }} · #{{ user.id }}</span>
                </span>
              </button>
            </div>
            <p v-if="selectedUserAlreadyHasRule" class="text-xs text-amber-600 dark:text-amber-400">{{ t('operationsConsole.affiliateRebateOverwriteHint') }}</p>
          </template>
        </div>
        <div v-else class="rounded-lg border border-slate-200 px-3 py-2 text-sm dark:border-dark-700">
          <div class="font-medium">{{ ruleDialog.selectedUser?.email || '-' }}</div>
          <div class="text-xs text-slate-500 dark:text-dark-400">{{ ruleDialog.selectedUser?.username || '-' }} · #{{ ruleDialog.editing.user_id }}</div>
        </div>

        <label class="flex items-center gap-2 text-sm">
          <Toggle v-model="ruleDialog.enabled" />
          <span>{{ t('operationsConsole.affiliateRebateEnabled') }}</span>
        </label>

        <div class="space-y-1">
          <label class="input-label">{{ t('operationsConsole.affiliateRebateConversionPercent') }}</label>
          <div class="flex items-center gap-2">
            <Input v-model="ruleDialog.conversionPercent" type="text" inputmode="decimal" data-testid="affiliate-rebate-conversion-input" />
            <span class="text-sm text-slate-500">%</span>
          </div>
          <p class="text-xs text-slate-500 dark:text-dark-400">{{ t('operationsConsole.affiliateRebateConversionHelp') }}</p>
        </div>

        <div class="space-y-1">
          <label class="input-label">{{ t('operationsConsole.affiliateRebateProbabilityPercent') }}</label>
          <div class="flex items-center gap-2">
            <Input v-model="ruleDialog.probabilityPercent" type="text" inputmode="decimal" data-testid="affiliate-rebate-probability-input" />
            <span class="text-sm text-slate-500">%</span>
          </div>
          <p class="text-xs text-slate-500 dark:text-dark-400">{{ t('operationsConsole.affiliateRebateProbabilityHelp') }}</p>
        </div>

        <div class="space-y-1">
          <label class="input-label">{{ t('operationsConsole.affiliateRebateThresholdAmount') }}</label>
          <Input v-model="ruleDialog.thresholdAmount" type="text" inputmode="decimal" data-testid="affiliate-rebate-threshold-input" />
          <p class="text-xs text-slate-500 dark:text-dark-400">{{ t('operationsConsole.affiliateRebateThresholdHelp') }}</p>
        </div>

        <p v-if="ruleDialog.error" class="text-sm text-red-600 dark:text-red-400" data-testid="affiliate-rebate-dialog-error">{{ ruleDialog.error }}</p>

        <div class="flex justify-end gap-2">
          <Button type="button" variant="outline" :disabled="ruleDialog.submitting" @click="closeRuleDialog">{{ t('common.cancel') }}</Button>
          <Button type="submit" :disabled="ruleDialog.submitting" data-testid="affiliate-rebate-save-rule">
            {{ ruleDialog.submitting ? t('operationsConsole.affiliateRebateSaving') : t('common.save') }}
          </Button>
        </div>
      </form>
    </BaseDialog>

    <ConfirmDialog
      :show="deleteTarget !== null"
      :title="t('operationsConsole.affiliateRebateDeleteTitle')"
      :message="deleteMessage"
      danger
      @confirm="confirmDeleteRule"
      @cancel="deleteTarget = null"
    />

    <AffiliateRebateSimulationDrawer
      :show="simulationOpen"
      :initial-rule="simulationInitialRule"
      :rules="rules"
      @close="closeSimulation"
    />
  </section>
</template>
