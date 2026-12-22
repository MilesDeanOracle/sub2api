<template>
  <div class="flex flex-col gap-2 rounded-xl border border-primary-200 bg-primary-50 px-4 py-3 text-sm dark:border-primary-900/40 dark:bg-primary-900/20 lg:flex-row lg:items-center lg:justify-between">
    <div class="flex min-w-0 items-start gap-2">
      <Icon name="infoCircle" size="sm" class="mt-0.5 shrink-0 text-primary-500 dark:text-primary-400" />
      <p class="leading-6 text-gray-700 dark:text-gray-200">
        <span class="font-semibold text-primary-700 dark:text-primary-300">{{ t('iqTest.promptLabel') }}：</span>{{ t('iqTest.degradeNotice') }}
      </p>
    </div>
    <span
      v-if="testing"
      class="inline-flex shrink-0 items-center gap-1.5 self-start pl-6 text-xs font-medium text-gray-600 dark:text-gray-300 lg:self-auto lg:pl-0"
    >
      <span class="h-2 w-2 animate-pulse rounded-full bg-primary-500"></span>
      {{ t('iqTest.testing') }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

withDefaults(defineProps<{
  testing?: boolean
}>(), {
  testing: false,
})

const { t } = useI18n()
</script>
