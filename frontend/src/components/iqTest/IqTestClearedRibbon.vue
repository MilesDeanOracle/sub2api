<template>
  <div class="pointer-events-none absolute -right-2.5 z-30 select-none" :style="{ top: props.top }">
    <div class="relative inline-flex items-center whitespace-nowrap rounded-l-[5px] rounded-tr-[5px] bg-[#f5222d] px-3 py-1.5 text-[13px] font-semibold leading-none text-white">
      {{ t('iqTest.accountClearedRibbon') }}
      <span
        class="absolute -bottom-[7px] right-0 h-[7px] w-[9px] bg-[#b81922]"
        style="clip-path: polygon(0 0, 100% 0, 0 100%);"
      ></span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = withDefaults(defineProps<{ top?: string }>(), { top: '0.5rem' })
</script>
