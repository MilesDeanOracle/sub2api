<template>
  <span
    class="whitespace-nowrap font-mono font-semibold"
    :class="marginColor"
    :title="t('resourcePool.accounts.profitMargin')"
  >
    {{ percent == null ? '—' : `${percent.toFixed(2)}%` }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  groupMultiplier?: number
  accountMultiplier: number
}>()

const { t } = useI18n()

// 表格和快速分组共用两位小数的利润率，按显示值分色，避免浮点误差影响临界值。
const percent = computed(() => {
  const { groupMultiplier: group, accountMultiplier: account } = props
  if (group == null || !Number.isFinite(group) || group <= 0 || !Number.isFinite(account) || account < 0) return null
  const value = Math.round((group - account) / group * 10000) / 100
  return Number.isFinite(value) ? value : null
})

const marginColor = computed(() => {
  if (percent.value == null) return 'text-slate-400'
  if (percent.value > 15) return 'text-green-800 dark:text-green-400'
  if (percent.value >= 10) return 'text-orange-600 dark:text-orange-400'
  return 'text-red-600 dark:text-red-400'
})
</script>
