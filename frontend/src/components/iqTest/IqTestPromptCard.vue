<template>
  <section class="rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800">
    <div class="flex items-center justify-between gap-3 px-4 pt-4 sm:px-5">
      <p class="text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400">
        {{ t('iqTest.promptLabel') }}
      </p>
      <span v-if="testing" class="inline-flex items-center gap-1.5 text-xs font-medium text-gray-600 dark:text-gray-300">
        <span class="h-2 w-2 animate-pulse rounded-full bg-primary-500"></span>
        {{ t('iqTest.testing') }}
      </span>
    </div>
    <p class="whitespace-pre-wrap break-words px-4 py-3 text-base font-medium leading-7 text-gray-900 dark:text-white sm:px-5">
      {{ prompt }}
    </p>
    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-gray-100 bg-gray-50 px-4 py-2.5 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-900/40 dark:text-dark-400 sm:px-5">
      <span>{{ t('iqTest.scheduledByBackend') }}</span>
      <span v-if="lastCompletedAt" class="tabular-nums">
        {{ t('iqTest.lastCompleted') }} {{ formatIqTestTime(lastCompletedAt, locale) }}
      </span>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { formatIqTestTime } from '@/utils/iqTestFormat'

withDefaults(defineProps<{
  prompt: string
  testing?: boolean
  lastCompletedAt?: string | null
}>(), {
  testing: false,
  lastCompletedAt: null,
})

const { t, locale } = useI18n()
</script>
