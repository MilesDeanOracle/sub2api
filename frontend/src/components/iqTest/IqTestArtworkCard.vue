<template>
  <article ref="root" class="min-w-0 rounded-2xl border border-gray-200 bg-white transition-shadow hover:shadow-sm dark:border-dark-700 dark:bg-dark-800">
    <header class="flex items-start justify-between gap-2 px-4 pt-3.5">
      <div class="min-w-0">
        <h3 class="truncate text-[15px] font-semibold text-gray-900 dark:text-white">{{ group.name }}</h3>
        <p v-if="group.current?.finished_at" class="mt-0.5 text-xs tabular-nums text-gray-500 dark:text-dark-400">
          {{ formatIqTestTime(group.current.finished_at, locale) }}
        </p>
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm flex-shrink-0"
        :disabled="!group.current"
        @click="openHistory"
      >
        {{ t('iqTest.historyCount', { count: group.history_count }) }}
      </button>
    </header>

    <div class="px-4 pt-3">
      <div class="relative">
        <div class="relative aspect-[4/3] overflow-hidden rounded-[10px] ring-1 ring-inset ring-gray-200 dark:ring-dark-700">
        <template v-if="group.current">
          <PelicanArtifactPreview
            v-if="html"
            :html="html"
            embedded
            fit-content
            :show-toolbar="false"
            aspect-ratio="4 / 3"
            :title="group.name"
            class="h-full"
          />
          <div v-else class="flex h-full items-center justify-center bg-gray-100 text-xs text-gray-500 dark:bg-dark-900 dark:text-dark-400">
            {{ loading ? t('iqTest.loading') : t('iqTest.noArtwork') }}
          </div>
          <IqTestModelBadge
            class="absolute bottom-2 left-2 z-10"
            :model="group.current.model"
            :effort="group.current.reasoning_effort"
          />
          <button
            type="button"
            class="absolute inset-0 z-20 cursor-pointer bg-transparent hover:bg-black/[0.03]"
            :aria-label="t('iqTest.viewHistory')"
            @click="openHistory"
          />
        </template>
        <div v-else class="flex h-full items-center justify-center bg-gray-100 text-xs text-gray-500 dark:bg-dark-900 dark:text-dark-400">
          {{ t('iqTest.noArtwork') }}
        </div>
        </div>
        <IqTestClearedRibbon v-if="group.current?.account_degraded" />
      </div>
    </div>

    <div v-if="group.current" class="flex flex-wrap items-center justify-between gap-2 px-4 pt-3 text-xs text-gray-500 dark:text-dark-400">
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
        <span>{{ t('iqTest.firstText') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(group.current.first_text_ms) }}</span></span>
        <span>{{ t('iqTest.duration') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(group.current.duration_ms) }}</span></span>
      </div>
      <button type="button" class="text-primary-600 hover:underline dark:text-primary-400" @click="openHistory">
        {{ t('iqTest.viewHistory') }} ›
      </button>
    </div>

    <div v-if="group.current" class="px-4 pb-3 pt-2">
      <IqTestPromptDisclosure :prompt="group.current.actual_prompt" />
    </div>
  </article>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import PelicanArtifactPreview from '@/components/pelican/PelicanArtifactPreview.vue'
import IqTestModelBadge from './IqTestModelBadge.vue'
import IqTestClearedRibbon from './IqTestClearedRibbon.vue'
import IqTestPromptDisclosure from './IqTestPromptDisclosure.vue'
import { iqTestAPI, type IqTestOverviewGroup } from '@/api/iqTest'
import { getCachedArtifact, storeArtifact } from '@/lib/pelican/contentCache'
import { formatIqTestMs, formatIqTestTime } from '@/utils/iqTestFormat'

const props = defineProps<{ group: IqTestOverviewGroup }>()
const emit = defineEmits<{ (e: 'open-history'): void }>()
const { t, locale } = useI18n()

const root = ref<HTMLElement | null>(null)
const visible = ref(false)
const html = ref<string | null>(null)
const loading = ref(false)
let observer: IntersectionObserver | undefined
let fetchSeq = 0

function openHistory() {
  emit('open-history')
}

async function load() {
  const id = props.group.current?.id
  if (!id || html.value !== null) return
  const seq = ++fetchSeq
  const cacheKey = `iq:${id}`
  const cached = getCachedArtifact(cacheKey)
  if (cached !== undefined) {
    html.value = cached
    return
  }
  loading.value = true
  try {
    const fetched = await iqTestAPI.runContent(id)
    storeArtifact(cacheKey, fetched)
    if (seq === fetchSeq && props.group.current?.id === id) html.value = fetched
  } catch {
    if (seq === fetchSeq) html.value = null
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

watch([visible, () => props.group.current?.id], ([inView]) => {
  if (inView) void load()
})

watch(() => props.group.current?.id, () => {
  fetchSeq++
  html.value = null
  loading.value = false
  if (visible.value) void load()
})

onMounted(() => {
  if (!('IntersectionObserver' in window)) {
    visible.value = true
    return
  }
  observer = new IntersectionObserver(entries => {
    visible.value = entries.some(e => e.isIntersecting)
  }, { rootMargin: '300px' })
  if (root.value) observer.observe(root.value)
})

onUnmounted(() => observer?.disconnect())
</script>

<style scoped>
:deep(.pelican-preview-frame) {
  pointer-events: none;
}
</style>
