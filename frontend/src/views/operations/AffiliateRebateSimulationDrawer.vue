<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { extractApiErrorMessage } from '@/utils/apiError'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import Icon from '@/components/icons/Icon.vue'
import {
  operationsApi,
  type AffiliateRebateConversionRule,
  type AffiliateRebateSimulationItem,
  type AffiliateRebateSimulationResult,
} from '@/api/admin/operationsConsole'

const props = withDefaults(defineProps<{
  show: boolean
  initialRule?: AffiliateRebateConversionRule | null
  rules?: AffiliateRebateConversionRule[]
}>(), {
  initialRule: null,
  rules: () => [],
})

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()

const MIN_COUNT = 1
const MAX_COUNT = 1000
const DEFAULT_COUNT = 100

const availableRules = ref<AffiliateRebateConversionRule[]>([])
const rulesLoading = ref(false)
const selectedUserID = ref('')
const countInput = ref(String(DEFAULT_COUNT))
const running = ref(false)
const error = ref('')
const result = ref<AffiliateRebateSimulationResult | null>(null)

function mergeRules(...groups: AffiliateRebateConversionRule[][]): AffiliateRebateConversionRule[] {
  const byID = new Map<number, AffiliateRebateConversionRule>()
  for (const group of groups) {
    for (const rule of group) {
      byID.set(rule.user_id, { ...rule })
    }
  }
  return Array.from(byID.values())
}

function ensureSelectedRule() {
  if (selectedUserID.value && availableRules.value.some(rule => String(rule.user_id) === selectedUserID.value)) return
  selectedUserID.value = availableRules.value[0] ? String(availableRules.value[0].user_id) : ''
}

async function loadRules() {
  rulesLoading.value = true
  try {
    const res = await operationsApi.affiliateRebateRules({ page: 1, page_size: 100, search: '' })
    availableRules.value = mergeRules(
      res.items || [],
      props.rules || [],
      props.initialRule ? [props.initialRule] : [],
    )
    ensureSelectedRule()
  } catch (err) {
    if (!availableRules.value.length) {
      error.value = extractApiErrorMessage(err, t('operationsConsole.affiliateRebateLoadFailed'))
    }
  } finally {
    rulesLoading.value = false
  }
}

async function prepare() {
  result.value = null
  error.value = ''
  running.value = false
  countInput.value = String(DEFAULT_COUNT)
  availableRules.value = mergeRules(props.initialRule ? [props.initialRule] : [], props.rules || [])
  selectedUserID.value = props.initialRule ? String(props.initialRule.user_id) : ''
  ensureSelectedRule()
  await loadRules()
}

watch(
  () => props.show,
  (open) => {
    if (open) void prepare()
  },
  { immediate: true },
)

watch(selectedUserID, (next, previous) => {
  if (previous && next !== previous) {
    result.value = null
    error.value = ''
  }
})

const selectedRule = computed<AffiliateRebateConversionRule | null>(() => {
  return availableRules.value.find(rule => String(rule.user_id) === selectedUserID.value) ?? null
})

function ruleLabel(rule: AffiliateRebateConversionRule): string {
  const identity = rule.email || rule.username || `#${rule.user_id}`
  return `${identity} · ${t('operationsConsole.affiliateRebateConversionPercent')} ${displayPercent(rule.conversion_percent)} · ${t('operationsConsole.affiliateRebateProbabilityPercent')} ${displayPercent(rule.probability_percent)} · ${t('operationsConsole.affiliateRebateThresholdAmount')} ${displayAmount(rule.threshold_amount)} · ${t('operationsConsole.affiliateRebateRebateRate')} ${displayPercent(rule.rebate_rate_percent)}`
}

function parseCount(raw: string): number | null {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const value = Number(trimmed)
  if (!Number.isInteger(value) || value < MIN_COUNT || value > MAX_COUNT) return null
  return value
}

async function runSimulation() {
  if (running.value) return
  const rule = selectedRule.value
  if (!rule) {
    error.value = t('operationsConsole.affiliateRebateSimulateRuleRequired')
    return
  }
  const count = parseCount(countInput.value)
  if (count === null) {
    error.value = t('operationsConsole.affiliateRebateSimulateCountInvalid')
    return
  }
  error.value = ''
  result.value = null
  running.value = true
  try {
    result.value = await operationsApi.simulateAffiliateRebate({
      user_id: rule.user_id,
      conversion_percent: rule.conversion_percent,
      probability_percent: rule.probability_percent,
      threshold_amount: rule.threshold_amount,
      count,
    })
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('operationsConsole.affiliateRebateSimulateFailed'))
  } finally {
    running.value = false
  }
}

function displayAmount(value: number): string {
  const rounded = Math.round(Number(value) * 1e8) / 1e8
  return rounded.toString()
}

function displayMoney(value: number): string {
  return `$${displayAmount(value)}`
}

function displayPercent(value: number): string {
  const rounded = Math.round(Number(value) * 100) / 100
  return `${rounded}%`
}

function signedNumber(value: number): string {
  const rounded = Math.round(Number(value) * 100) / 100
  return `${rounded > 0 ? '+' : ''}${rounded}`
}

function statusLabel(status: AffiliateRebateSimulationItem['status']): string {
  switch (status) {
    case 'below_threshold':
      return t('operationsConsole.affiliateRebateSimulateStatusBelowThreshold')
    case 'probability_missed':
      return t('operationsConsole.affiliateRebateSimulateStatusProbabilityMissed')
    case 'converted':
      return t('operationsConsole.affiliateRebateSimulateStatusConverted')
    case 'converted_to_zero':
      return t('operationsConsole.affiliateRebateSimulateStatusConvertedToZero')
    default:
      return status
  }
}

function statusClass(status: AffiliateRebateSimulationItem['status']): string {
  switch (status) {
    case 'converted':
      return 'bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-800'
    case 'converted_to_zero':
      return 'bg-rose-50 text-rose-700 ring-rose-200 dark:bg-rose-950/40 dark:text-rose-300 dark:ring-rose-800'
    case 'probability_missed':
      return 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-800'
    default:
      return 'bg-slate-100 text-slate-600 ring-slate-200 dark:bg-dark-800 dark:text-dark-300 dark:ring-dark-700'
  }
}

const summaryCards = computed(() => {
  const current = result.value
  if (!current) return []
  const summary = current.summary
  return [
    {
      key: 'sample',
      label: t('operationsConsole.affiliateRebateSimulateSampleCount'),
      value: String(summary.count),
      detail: t('operationsConsole.affiliateRebateSimulateSampleDetail'),
    },
    {
      key: 'eligible',
      label: t('operationsConsole.affiliateRebateSimulateEligibleCount'),
      value: String(summary.eligible_count),
      detail: t('operationsConsole.affiliateRebateSimulateEligibleDetail', { count: summary.below_threshold_count }),
    },
    {
      key: 'converted',
      label: t('operationsConsole.affiliateRebateSimulateConvertedCount'),
      value: String(summary.converted_count),
      detail: t('operationsConsole.affiliateRebateSimulateConvertedDetail', {
        missed: summary.probability_missed_count,
        zero: summary.zero_base_count,
      }),
    },
    {
      key: 'actual_rate',
      label: t('operationsConsole.affiliateRebateSimulateActualRate'),
      value: displayPercent(summary.actual_conversion_rate),
      detail: t('operationsConsole.affiliateRebateSimulateActualRateDetail', {
        probability: displayAmount(summary.configured_probability_percent),
      }),
    },
    {
      key: 'original_total',
      label: t('operationsConsole.affiliateRebateSimulateOriginalTotal'),
      value: displayMoney(summary.original_base_total),
      detail: t('operationsConsole.affiliateRebateSimulateAverageDetail', {
        average: displayMoney(summary.average_recharge_amount),
      }),
    },
    {
      key: 'converted_total',
      label: t('operationsConsole.affiliateRebateSimulateConvertedTotal'),
      value: displayMoney(summary.converted_base_total),
      detail: t('operationsConsole.affiliateRebateSimulateOverallRateDetail', {
        rate: displayAmount(summary.overall_conversion_rate),
      }),
    },
    {
      key: 'reduction_total',
      label: t('operationsConsole.affiliateRebateSimulateReductionTotal'),
      value: displayMoney(summary.reduction_total),
      detail: t('operationsConsole.affiliateRebateSimulateReductionDetail', {
        rate: displayAmount(summary.reduction_rate),
      }),
    },
    {
      key: 'rebate_total',
      label: t('operationsConsole.affiliateRebateSimulateRebateTotal'),
      value: displayMoney(summary.rebate_amount_total),
      detail: t('operationsConsole.affiliateRebateSimulateRebateRateDetail', {
        rate: displayAmount(summary.rebate_rate_percent),
      }),
    },
  ]
})

const reportBullets = computed(() => {
  const current = result.value
  if (!current) return []
  const summary = current.summary
  const report = current.report
  const bullets = [
    t('operationsConsole.affiliateRebateSimulateReportSample', {
      count: summary.count,
      average: displayMoney(summary.average_recharge_amount),
      eligible: summary.eligible_count,
      threshold: displayAmount(summary.threshold_amount),
      below: summary.below_threshold_count,
    }),
    t('operationsConsole.affiliateRebateSimulateReportRate', {
      conversion: displayAmount(summary.configured_conversion_percent),
      probability: displayAmount(summary.configured_probability_percent),
      converted: summary.converted_count,
      actual: displayAmount(summary.actual_conversion_rate),
      deviation: signedNumber(report.deviation_percent),
    }),
    t('operationsConsole.affiliateRebateSimulateReportReduction', {
      original: displayMoney(summary.original_base_total),
      converted: displayMoney(summary.converted_base_total),
      reduction: displayMoney(summary.reduction_total),
      rate: displayAmount(summary.reduction_rate),
    }),
    t('operationsConsole.affiliateRebateSimulateReportRebate', {
      rate: displayAmount(summary.rebate_rate_percent),
      total: displayMoney(summary.rebate_amount_total),
    }),
  ]
  if (summary.zero_base_count > 0) {
    bullets.push(t('operationsConsole.affiliateRebateSimulateReportZero', { count: summary.zero_base_count }))
  }
  switch (report.verdict) {
    case 'normal':
      bullets.push(t('operationsConsole.affiliateRebateSimulateReportVerdictNormal', {
        tolerance: displayAmount(report.tolerance_percent),
      }))
      break
    case 'high':
      bullets.push(t('operationsConsole.affiliateRebateSimulateReportVerdictHigh', {
        deviation: displayAmount(Math.abs(report.deviation_percent)),
        tolerance: displayAmount(report.tolerance_percent),
      }))
      break
    case 'low':
      bullets.push(t('operationsConsole.affiliateRebateSimulateReportVerdictLow', {
        deviation: displayAmount(Math.abs(report.deviation_percent)),
        tolerance: displayAmount(report.tolerance_percent),
      }))
      break
    default:
      bullets.push(t('operationsConsole.affiliateRebateSimulateReportVerdictInsufficient', {
        eligible: summary.eligible_count,
      }))
  }
  bullets.push(t('operationsConsole.affiliateRebateSimulateReportNote'))
  return bullets
})
</script>

<template>
  <Teleport to="body">
    <div v-if="show" class="fixed inset-0 z-50" data-testid="affiliate-rebate-simulation-drawer">
      <div class="absolute inset-0 bg-slate-900/40 backdrop-blur-[1px]" @click="emit('close')"></div>
      <aside
        class="simulation-drawer absolute inset-y-0 right-0 flex w-full max-w-4xl flex-col bg-white shadow-2xl dark:bg-dark-900"
        role="dialog"
        aria-modal="true"
        aria-labelledby="affiliate-rebate-simulation-title"
      >
        <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-4 py-3 dark:border-dark-800">
          <div class="min-w-0">
            <h3 id="affiliate-rebate-simulation-title" class="truncate text-base font-semibold text-slate-900 dark:text-white">
              {{ t('operationsConsole.affiliateRebateSimulateTitle') }}
            </h3>
            <p class="mt-0.5 text-xs text-slate-500 dark:text-dark-300">
              {{ t('operationsConsole.affiliateRebateSimulateHint') }}
            </p>
          </div>
          <button
            type="button"
            class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-dark-800 dark:hover:text-slate-200"
            :aria-label="t('operationsConsole.affiliateRebateSimulateClose')"
            data-testid="affiliate-rebate-simulation-close"
            @click="emit('close')"
          >
            <Icon name="x" size="sm" />
          </button>
        </header>

        <div class="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4">
          <form
            class="space-y-4 rounded-xl border border-slate-200 p-4 dark:border-dark-800"
            data-testid="affiliate-rebate-simulation-form"
            @submit.prevent="runSimulation"
          >
            <div class="space-y-2">
              <label class="input-label" for="affiliate-rebate-simulate-rule">{{ t('operationsConsole.affiliateRebateSimulateRuleLabel') }}</label>
              <select
                id="affiliate-rebate-simulate-rule"
                v-model="selectedUserID"
                class="input h-10 w-full py-0"
                :disabled="rulesLoading && !availableRules.length"
                data-testid="affiliate-rebate-simulation-rule"
              >
                <option v-if="!availableRules.length" value="">{{ t('operationsConsole.affiliateRebateSimulateNoRules') }}</option>
                <option v-for="rule in availableRules" :key="rule.user_id" :value="String(rule.user_id)">
                  {{ ruleLabel(rule) }}
                </option>
              </select>
              <div v-if="selectedRule" class="flex flex-wrap items-center gap-2 text-xs text-slate-500 dark:text-dark-300">
                <span class="inline-flex items-center rounded-full bg-slate-100 px-2 py-0.5 font-medium text-slate-700 dark:bg-dark-800 dark:text-slate-200">
                  {{ selectedRule.email || selectedRule.username || `#${selectedRule.user_id}` }}
                </span>
                <span>{{ t('operationsConsole.affiliateRebateConversionPercent') }} {{ displayPercent(selectedRule.conversion_percent) }}</span>
                <span>{{ t('operationsConsole.affiliateRebateProbabilityPercent') }} {{ displayPercent(selectedRule.probability_percent) }}</span>
                <span data-testid="affiliate-rebate-simulation-threshold">{{ t('operationsConsole.affiliateRebateThresholdAmount') }} {{ displayAmount(selectedRule.threshold_amount) }}</span>
                <span data-testid="affiliate-rebate-simulation-rebate-rate">{{ t('operationsConsole.affiliateRebateRebateRate') }} {{ displayPercent(selectedRule.rebate_rate_percent) }}</span>
                <span v-if="!selectedRule.enabled" class="text-amber-600 dark:text-amber-300">
                  {{ t('operationsConsole.affiliateRebateSimulateRuleDisabled') }}
                </span>
              </div>
            </div>

            <div class="space-y-2">
              <label class="input-label" for="affiliate-rebate-simulate-count">{{ t('operationsConsole.affiliateRebateSimulateCountLabel') }}</label>
              <div class="max-w-xs">
                <Input
                  id="affiliate-rebate-simulate-count"
                  v-model="countInput"
                  type="text"
                  inputmode="numeric"
                  :placeholder="t('operationsConsole.affiliateRebateSimulateCountPlaceholder')"
                  data-testid="affiliate-rebate-simulation-count"
                />
              </div>
              <p class="text-xs text-slate-500 dark:text-dark-400">{{ t('operationsConsole.affiliateRebateSimulateCountHelp') }}</p>
            </div>

            <p v-if="error" class="text-sm text-red-600 dark:text-red-400" data-testid="affiliate-rebate-simulation-error">{{ error }}</p>

            <div class="flex items-center justify-end">
              <Button
                type="submit"
                size="sm"
                :disabled="running || !selectedRule"
                data-testid="affiliate-rebate-simulation-start"
              >
                <Icon name="play" size="xs" />
                {{ running ? t('operationsConsole.affiliateRebateSimulateRunning') : t('operationsConsole.affiliateRebateSimulateStart') }}
              </Button>
            </div>
          </form>

          <div
            v-if="!result"
            class="rounded-xl border border-dashed border-slate-300 px-4 py-10 text-center text-sm text-slate-500 dark:border-dark-700 dark:text-dark-300"
            data-testid="affiliate-rebate-simulation-empty"
          >
            {{ running ? t('operationsConsole.affiliateRebateSimulateRunning') : t('operationsConsole.affiliateRebateSimulateEmpty') }}
          </div>

          <template v-else>
            <section class="space-y-2">
              <h4 class="text-sm font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.affiliateRebateSimulateResultsTitle') }}
              </h4>
              <div class="max-h-[420px] overflow-auto rounded-xl border border-slate-200 dark:border-dark-800">
                <table class="min-w-full divide-y divide-slate-200 text-sm dark:divide-dark-800">
                  <thead class="sticky top-0 z-10 bg-slate-50 text-xs uppercase text-slate-500 dark:bg-dark-950 dark:text-dark-400">
                    <tr>
                      <th class="whitespace-nowrap px-3 py-2 text-left font-medium">{{ t('operationsConsole.affiliateRebateSimulateIndex') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-right font-medium">{{ t('operationsConsole.affiliateRebateSimulateRecharge') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-center font-medium">{{ t('operationsConsole.affiliateRebateSimulateEligible') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-left font-medium">{{ t('operationsConsole.affiliateRebateSimulateStatus') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-right font-medium">{{ t('operationsConsole.affiliateRebateSimulateConvertedBase') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-right font-medium">{{ t('operationsConsole.affiliateRebateSimulateReduction') }}</th>
                      <th class="whitespace-nowrap px-3 py-2 text-right font-medium">{{ t('operationsConsole.affiliateRebateSimulateRebateAmount') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-slate-100 dark:divide-dark-800">
                    <tr v-for="item in result.items" :key="item.index" data-testid="affiliate-rebate-simulation-row">
                      <td class="whitespace-nowrap px-3 py-2 text-xs tabular-nums text-slate-500 dark:text-dark-300">{{ item.index }}</td>
                      <td class="whitespace-nowrap px-3 py-2 text-right tabular-nums">{{ displayMoney(item.recharge_amount) }}</td>
                      <td class="whitespace-nowrap px-3 py-2 text-center text-xs">
                        {{ t(item.conversion_eligible ? 'operationsConsole.affiliateRebateSimulateEligibleYes' : 'operationsConsole.affiliateRebateSimulateEligibleNo') }}
                      </td>
                      <td class="whitespace-nowrap px-3 py-2">
                        <span class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ring-1" :class="statusClass(item.status)">
                          {{ statusLabel(item.status) }}
                        </span>
                      </td>
                      <td class="whitespace-nowrap px-3 py-2 text-right tabular-nums">{{ displayMoney(item.converted_base_amount) }}</td>
                      <td class="whitespace-nowrap px-3 py-2 text-right tabular-nums">{{ displayMoney(item.reduction_amount) }}</td>
                      <td class="whitespace-nowrap px-3 py-2 text-right tabular-nums" data-testid="affiliate-rebate-simulation-row-rebate">{{ displayMoney(item.rebate_amount) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>

            <section class="space-y-2" data-testid="affiliate-rebate-simulation-summary">
              <h4 class="text-sm font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.affiliateRebateSimulateSummaryTitle') }}
              </h4>
              <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <div v-for="card in summaryCards" :key="card.key" class="rounded-xl border border-slate-200 bg-slate-50/60 px-3 py-2.5 dark:border-dark-800 dark:bg-dark-950/40">
                  <div class="text-xs text-slate-500 dark:text-dark-300">{{ card.label }}</div>
                  <div class="mt-1 text-lg font-semibold tabular-nums text-slate-900 dark:text-white">{{ card.value }}</div>
                  <div class="mt-0.5 text-[11px] text-slate-500 dark:text-dark-400">{{ card.detail }}</div>
                </div>
              </div>
            </section>

            <section class="space-y-2" data-testid="affiliate-rebate-simulation-report">
              <h4 class="text-sm font-semibold text-slate-900 dark:text-white">
                {{ t('operationsConsole.affiliateRebateSimulateReportTitle') }}
              </h4>
              <ul class="space-y-1.5 rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm leading-6 text-slate-700 dark:border-dark-800 dark:bg-dark-950/30 dark:text-slate-200">
                <li v-for="(bullet, index) in reportBullets" :key="index" class="flex gap-2">
                  <span class="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-primary-500"></span>
                  <span>{{ bullet }}</span>
                </li>
              </ul>
            </section>
          </template>
        </div>
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
@keyframes simulation-drawer-in {
  from {
    transform: translateX(100%);
  }
  to {
    transform: translateX(0);
  }
}

.simulation-drawer {
  animation: simulation-drawer-in 0.2s ease-out;
}
</style>
