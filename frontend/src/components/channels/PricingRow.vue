<template>
  <div class="flex justify-between gap-2">
    <span class="text-gray-500 dark:text-gray-400">{{ label }}</span>
    <span class="font-mono">{{ display }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { formatScaled } from '@/utils/pricing'

const props = withDefaults(
  defineProps<{
    label: string
    value: number | null
    unit: string
    scale: number
    /** 展示用货币/计价单位前缀；默认 "$"。 */
    priceUnit?: string
  }>(),
  { value: null, priceUnit: '$' }
)

const display = computed(() =>
  props.value == null
    ? '-'
    : `${formatScaled(props.value, props.scale, 0, props.priceUnit)} ${props.unit}`
)
</script>
