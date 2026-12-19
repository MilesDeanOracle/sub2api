<template>
  <details class="group text-xs text-gray-500 dark:text-dark-400">
    <summary class="flex cursor-pointer list-none items-center gap-1 select-none hover:text-gray-700 dark:hover:text-gray-200">
      <Icon name="chevronRight" size="xs" class="transition-transform group-open:rotate-90" />
      {{ t('iqTest.actualPrompt') }}
    </summary>
    <p class="mt-1.5 whitespace-pre-wrap break-words rounded-lg bg-gray-50 px-3 py-2 text-gray-600 dark:bg-dark-900/50 dark:text-gray-300">
      {{ prompt }}
    </p>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ prompt: string }>()

const { t } = useI18n()
</script>
