<template>
  <article ref="root" class="min-w-0 rounded-xl border border-gray-200 bg-white transition-shadow hover:shadow-sm dark:border-dark-700 dark:bg-dark-800">
    <header class="flex items-start justify-between gap-2 px-3 pt-3">
      <div class="min-w-0">
        <h3 class="truncate text-sm font-semibold text-gray-900 dark:text-white">{{ group.name }}</h3>
        <p v-if="group.current?.finished_at" class="mt-0.5 text-[11px] tabular-nums text-gray-500 dark:text-dark-400">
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

    <div class="px-3 pt-2.5">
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

    <div v-if="group.current" class="flex flex-wrap items-center justify-between gap-2 px-3 pt-2 text-[11px] text-gray-500 dark:text-dark-400">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span>{{ t('iqTest.firstText') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(group.current.first_text_ms) }}</span></span>
        <span>{{ t('iqTest.duration') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(group.current.duration_ms) }}</span></span>
      </div>
      <button type="button" class="text-primary-600 hover:underline dark:text-primary-400" @click="openHistory">
        {{ t('iqTest.viewHistory') }} ›
      </button>
    </div>

    <div v-if="group.current" class="px-3 pb-2.5 pt-1.5">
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

const MAX_RETRIES = 3
const root = ref<HTMLElement | null>(null)
const visible = ref(false)
const html = ref<string | null>(null)
const loading = ref(false)
let observer: IntersectionObserver | undefined
let fetchSeq = 0
let retryTimer: ReturnType<typeof setTimeout> | undefined
let retryAttempts = 0
let unmounted = false

function openHistory() {
  emit('open-history')
}

function clearRetry() {
  if (retryTimer) {
    clearTimeout(retryTimer)
    retryTimer = undefined
  }
}

function scheduleRetry(id: number) {
  if (unmounted || retryTimer || retryAttempts >= MAX_RETRIES) return
  retryAttempts++
  const delay = 600 * retryAttempts
  retryTimer = setTimeout(() => {
    retryTimer = undefined
    if (unmounted || !visible.value || props.group.current?.id !== id || html.value !== null) return
    void load()
  }, delay)
}

async function load() {
  const id = props.group.current?.id
  if (!id || html.value !== null) return
  const seq = ++fetchSeq
  const cacheKey = `iq:${id}`
  const cached = getCachedArtifact(cacheKey)
  if (cached !== undefined) {
    html.value = cached
    loading.value = false
    retryAttempts = 0
    clearRetry()
    return
  }
  loading.value = true
  try {
    const fetched = await iqTestAPI.runContent(id)
    if (!fetched.trim()) throw new Error('empty artifact')
    if (unmounted) return
    storeArtifact(cacheKey, fetched)
    if (seq === fetchSeq && props.group.current?.id === id) {
      html.value = fetched
      retryAttempts = 0
      clearRetry()
    }
  } catch {
    if (!unmounted && seq === fetchSeq && props.group.current?.id === id) {
      html.value = null
      if (visible.value) scheduleRetry(id)
    }
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

function resetForRun() {
  fetchSeq++
  clearRetry()
  retryAttempts = 0
  html.value = null
  loading.value = false
}

watch([visible, () => props.group.current?.id] as const, ([inView, id], [wasInView, prevId]) => {
  if (id !== prevId) resetForRun()
  if (!inView || id === null || id === undefined) return
  // Re-entering the viewport after a failure gets a fresh retry budget.
  if (!wasInView && id === prevId && html.value === null) {
    retryAttempts = 0
    clearRetry()
  }
  void load()
})

// Auto-refresh replaces the group object; retry a previously failed load even
// when the current run id did not change.
watch(() => props.group, () => {
  if (!visible.value || loading.value || !props.group.current?.id || html.value !== null) return
  retryAttempts = 0
  clearRetry()
  void load()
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

onUnmounted(() => {
  unmounted = true
  fetchSeq++
  clearRetry()
  observer?.disconnect()
})
</script>

<style scoped>
:deep(.pelican-preview-frame) {
  pointer-events: none;
}
</style>
