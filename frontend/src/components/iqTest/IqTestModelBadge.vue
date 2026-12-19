<template>
  <div class="inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 rounded-md bg-black/70 px-2 py-1 text-xs text-white backdrop-blur-sm">
    <span class="h-2 w-2 flex-shrink-0 rounded-full bg-emerald-400 shadow-[0_0_6px] shadow-emerald-400"></span>
    <span class="truncate font-mono font-bold">{{ model }}</span>
    <span class="flex-shrink-0 rounded bg-amber-500/20 px-1.5 py-0.5 text-amber-200">
      {{ t('iqTest.thinking', { effort: effort || t('iqTest.defaultEffort') }) }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  model: string
  effort?: string
}>()

const { t } = useI18n()
</script>
