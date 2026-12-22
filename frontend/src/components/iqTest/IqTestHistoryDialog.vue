<template>
  <BaseDialog :show="show" :title="dialogTitle" width="extra-wide" @close="emit('close')">
    <div v-if="loading" class="py-16 text-center text-sm text-gray-500 dark:text-dark-400">
      {{ t('iqTest.loading') }}
    </div>
    <div v-else-if="failed" class="py-16 text-center text-sm text-gray-500 dark:text-dark-400">
      <p>{{ t('iqTest.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary mt-3" @click="loadRuns">{{ t('iqTest.retry') }}</button>
    </div>
    <div v-else-if="data && data.items.length > 0" class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px]">
      <div class="min-w-0 space-y-3">
        <div v-if="selectedHtml" class="relative">
          <div class="overflow-hidden rounded-xl">
            <PelicanArtifactPreview
              :html="selectedHtml"
              fit-content
              aspect-ratio="4 / 3"
              :allow-new-tab="false"
              :title="selectedRun?.model || group?.name || ''"
            />
          </div>
          <IqTestClearedRibbon v-if="selectedRun?.account_degraded" top="2.75rem" />
        </div>
        <div v-else class="flex aspect-[4/3] flex-col items-center justify-center gap-2 rounded-xl bg-gray-100 text-xs text-gray-500 ring-1 ring-inset ring-gray-200 dark:bg-dark-900 dark:text-dark-400 dark:ring-dark-700">
          <span>{{ selectedLoading ? t('iqTest.loading') : selectedFailed ? t('iqTest.loadFailed') : t('iqTest.noArtwork') }}</span>
          <button v-if="selectedFailed && !selectedLoading" type="button" class="btn btn-secondary btn-sm" @click="retrySelected">
            {{ t('iqTest.retry') }}
          </button>
        </div>
        <template v-if="selectedRun">
          <IqTestModelBadge :model="selectedRun.model" :effort="selectedRun.reasoning_effort" />
          <div class="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-gray-500 dark:text-dark-400">
            <span class="tabular-nums">{{ formatIqTestTime(selectedRun.finished_at, locale) }}</span>
            <span>{{ t('iqTest.firstText') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(selectedRun.first_text_ms) }}</span></span>
            <span>{{ t('iqTest.duration') }} <span class="font-medium tabular-nums text-gray-800 dark:text-gray-200">{{ formatIqTestMs(selectedRun.duration_ms) }}</span></span>
          </div>
          <IqTestPromptDisclosure :prompt="selectedRun.actual_prompt" />
        </template>
      </div>

      <aside class="min-w-0">
        <div class="mb-2 flex h-7 items-center justify-between">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.recentRuns') }}</h3>
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.runCount', { count: data.items.length }) }}</span>
        </div>
        <div class="max-h-[60vh] space-y-2 overflow-y-auto p-0.5 pr-1.5">
          <button
            v-for="item in data.items"
            :key="item.id"
            type="button"
            class="w-full rounded-xl border border-gray-200 bg-white p-3 text-left transition-shadow hover:shadow-sm dark:border-dark-700 dark:bg-dark-800"
            :class="selectedId === item.id ? 'ring-2 ring-primary-500' : ''"
            @click="selectRun(item.id)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs tabular-nums text-gray-600 dark:text-gray-300">{{ formatIqTestTime(item.finished_at, locale) }}</span>
              <span v-if="data?.current_id === item.id" class="rounded-full bg-primary-50 px-1.5 py-0.5 text-[10px] font-medium text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">
                {{ t('iqTest.current') }}
              </span>
            </div>
            <div class="mt-1 flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-dark-400">
              <span class="truncate font-mono">{{ item.model }}</span>
              <span class="flex-shrink-0 tabular-nums">{{ formatIqTestMs(item.duration_ms) }}</span>
            </div>
            <div v-if="item.reasoning_effort" class="mt-0.5 text-[11px] text-amber-600 dark:text-amber-400">
              {{ t('iqTest.thinking', { effort: item.reasoning_effort }) }}
            </div>
          </button>
        </div>
      </aside>
    </div>
    <div v-else class="py-16 text-center text-sm text-gray-500 dark:text-dark-400">
      {{ t('iqTest.historyEmpty') }}
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PelicanArtifactPreview from '@/components/pelican/PelicanArtifactPreview.vue'
import IqTestModelBadge from './IqTestModelBadge.vue'
import IqTestClearedRibbon from './IqTestClearedRibbon.vue'
import IqTestPromptDisclosure from './IqTestPromptDisclosure.vue'
import { iqTestAPI, type IqTestOverviewGroup, type IqTestTargetRuns } from '@/api/iqTest'
import { getCachedArtifact, storeArtifact } from '@/lib/pelican/contentCache'
import { formatIqTestMs, formatIqTestTime } from '@/utils/iqTestFormat'

const props = defineProps<{
  show: boolean
  group: IqTestOverviewGroup | null
}>()
const emit = defineEmits<{ (e: 'close'): void }>()
const { t, locale } = useI18n()

const MAX_RETRIES = 3
const loading = ref(false)
const failed = ref(false)
const data = ref<IqTestTargetRuns | null>(null)
const selectedId = ref<number | null>(null)
const selectedHtml = ref<string | null>(null)
const selectedLoading = ref(false)
const selectedFailed = ref(false)
let fetchSeq = 0
let retryTimer: ReturnType<typeof setTimeout> | undefined
let retryAttempts = 0
let unmounted = false

const dialogTitle = computed(() => t('iqTest.historyTitle', { name: props.group?.name || '' }))
const selectedRun = computed(() => data.value?.items.find(item => item.id === selectedId.value) || null)

function clearRetry() {
  if (retryTimer) {
    clearTimeout(retryTimer)
    retryTimer = undefined
  }
}

function scheduleRetry(id: number) {
  if (unmounted || retryTimer || retryAttempts >= MAX_RETRIES || !props.show) return
  retryAttempts++
  const delay = 700 * retryAttempts
  retryTimer = setTimeout(() => {
    retryTimer = undefined
    if (unmounted || !props.show || selectedId.value !== id) return
    void loadContent(id)
  }, delay)
}

async function loadContent(id: number) {
  const seq = ++fetchSeq
  clearRetry()
  selectedLoading.value = true
  selectedFailed.value = false
  const cacheKey = `iq:${id}`
  const cached = getCachedArtifact(cacheKey)
  if (cached !== undefined) {
    selectedHtml.value = cached
    selectedLoading.value = false
    retryAttempts = 0
    return
  }
  selectedHtml.value = null
  try {
    const fetched = await iqTestAPI.runContent(id)
    if (!fetched.trim()) throw new Error('empty artifact')
    if (unmounted) return
    storeArtifact(cacheKey, fetched)
    if (seq === fetchSeq && selectedId.value === id) {
      selectedHtml.value = fetched
      retryAttempts = 0
    }
  } catch {
    if (!unmounted && seq === fetchSeq && selectedId.value === id) {
      selectedHtml.value = null
      selectedFailed.value = true
      scheduleRetry(id)
    }
  } finally {
    if (seq === fetchSeq) selectedLoading.value = false
  }
}

function retrySelected() {
  if (selectedId.value === null) return
  retryAttempts = 0
  clearRetry()
  void loadContent(selectedId.value)
}

function selectRun(id: number) {
  retryAttempts = 0
  clearRetry()
  selectedId.value = id
  void loadContent(id)
}

async function loadRuns() {
  if (!props.group) return
  clearRetry()
  fetchSeq++
  retryAttempts = 0
  loading.value = true
  failed.value = false
  data.value = null
  selectedId.value = null
  selectedHtml.value = null
  selectedFailed.value = false
  try {
    const result = await iqTestAPI.targetRuns(props.group.target_id)
    data.value = result
    const preferred = result.current_id ?? result.items[0]?.id ?? null
    if (preferred !== null) selectRun(preferred)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

watch(() => [props.show, props.group?.target_id] as const, ([show]) => {
  if (show) {
    void loadRuns()
  } else {
    clearRetry()
  }
}, { immediate: true })

onUnmounted(() => {
  unmounted = true
  fetchSeq++
  clearRetry()
})
</script>
