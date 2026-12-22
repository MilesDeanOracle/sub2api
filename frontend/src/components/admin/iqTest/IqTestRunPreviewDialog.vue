<template>
  <BaseDialog :show="show" :title="t('iqTest.admin.runs.previewTitle')" width="extra-wide" @close="emit('close')">
    <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
      <div class="min-w-0">
        <PelicanArtifactPreview
          v-if="html"
          :html="html"
          fit-content
          aspect-ratio="4 / 3"
          :title="run ? `${run.group_name} · ${run.model}` : 'IQ test'"
        />
        <div v-else class="flex aspect-[4/3] items-center justify-center rounded-xl bg-gray-100 px-6 text-center text-xs text-gray-500 ring-1 ring-inset ring-gray-200 dark:bg-dark-900 dark:text-dark-400 dark:ring-dark-700">
          {{ loading ? t('iqTest.admin.common.loading') : placeholderText }}
        </div>
        <details v-if="html" class="mt-3 text-xs">
          <summary class="cursor-pointer text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.runs.htmlSource') }}</summary>
          <pre class="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-gray-600 dark:bg-dark-900/50 dark:text-gray-300">{{ html }}</pre>
        </details>
        <div v-if="loadError" class="mt-2 flex items-center gap-2 text-sm text-red-600 dark:text-red-400">
          <span>{{ loadError }}</span>
          <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('iqTest.retry') }}</button>
        </div>
      </div>
      <aside v-if="run" class="min-w-0 space-y-3 text-sm">
        <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-xs">
          <dt class="text-gray-500 dark:text-dark-400">ID</dt><dd class="font-mono tabular-nums">{{ run.id }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.target') }}</dt><dd class="break-words">{{ run.group_name }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.account') }}</dt><dd class="break-words">{{ run.account_id ? `${run.account_name || `#${run.account_id}`} (#${run.account_id})` : '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.model') }}</dt><dd class="break-all font-mono">{{ run.model }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.trigger') }}</dt><dd>{{ run.trigger_type === 'manual' ? t('iqTest.admin.runs.triggerManual') : t('iqTest.admin.runs.triggerScheduled') }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.status') }}</dt><dd>{{ statusLabel(run.status) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">Protocol</dt><dd>{{ run.protocol }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.time') }}</dt><dd class="tabular-nums">{{ formatIqTestTime(run.finished_at || run.queued_at, locale) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.firstText') }}</dt><dd class="tabular-nums">{{ formatIqTestMs(run.first_text_ms) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">TTFT</dt><dd class="tabular-nums">{{ formatIqTestMs(run.ttft_ms) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">First reasoning</dt><dd class="tabular-nums">{{ formatIqTestMs(run.first_reasoning_ms) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.duration') }}</dt><dd class="tabular-nums">{{ formatIqTestMs(run.duration_ms) }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">Input tokens</dt><dd class="tabular-nums">{{ run.input_tokens ?? '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.outputTokens') }}</dt><dd class="tabular-nums">{{ run.output_tokens ?? '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">Reasoning tokens</dt><dd class="tabular-nums">{{ run.reasoning_tokens ?? '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.runs.tps') }}</dt><dd class="tabular-nums">{{ run.tps != null ? run.tps.toFixed(1) : '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">HTML bytes</dt><dd class="tabular-nums">{{ run.html_bytes ?? '—' }}</dd>
          <dt class="text-gray-500 dark:text-dark-400">Prompt v</dt><dd class="tabular-nums">{{ run.prompt_version }}</dd>
        </dl>
        <div v-if="run.error_code || run.error_message" class="rounded-lg border border-red-200 bg-red-50 p-3 text-xs text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300">
          <p class="font-mono font-medium">{{ run.error_code }}</p>
          <p class="mt-1 whitespace-pre-wrap break-words">{{ run.error_message }}</p>
        </div>
        <div>
          <h4 class="mb-1 text-xs font-semibold text-gray-700 dark:text-gray-300">{{ t('iqTest.actualPrompt') }}</h4>
          <p class="whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-900/50 dark:text-gray-300">{{ run.actual_prompt }}</p>
        </div>
      </aside>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PelicanArtifactPreview from '@/components/pelican/PelicanArtifactPreview.vue'
import { iqTestAdminAPI, type IqTestRun } from '@/api/admin/iqTest'
import { getCachedArtifact, storeArtifact } from '@/lib/pelican/contentCache'
import { formatIqTestMs, formatIqTestTime } from '@/utils/iqTestFormat'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  show: boolean
  run: IqTestRun | null
}>()
const emit = defineEmits<{ (e: 'close'): void }>()
const { t, locale } = useI18n()

const html = ref<string | null>(null)
const loading = ref(false)
const loadError = ref('')
let fetchSeq = 0

const placeholderText = computed(() => {
  const status = props.run?.status
  if (status === 'queued' || status === 'running') return t('iqTest.admin.runs.previewPending')
  if (status === 'failed' || status === 'cancelled') return t('iqTest.admin.runs.previewUnavailable')
  return t('iqTest.admin.runs.preview')
})

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    queued: t('iqTest.admin.runs.statusQueued'),
    running: t('iqTest.admin.runs.statusRunning'),
    succeeded: t('iqTest.admin.runs.statusSucceeded'),
    failed: t('iqTest.admin.runs.statusFailed'),
    cancelled: t('iqTest.admin.runs.statusCancelled'),
  }
  return map[status] || status
}

async function load() {
  const id = props.run?.id
  html.value = null
  loadError.value = ''
  if (!props.show || !id || props.run?.status !== 'succeeded') return
  const seq = ++fetchSeq
  const cacheKey = `iq:${id}`
  const cached = getCachedArtifact(cacheKey)
  if (cached !== undefined) {
    html.value = cached
    return
  }
  loading.value = true
  try {
    const fetched = await iqTestAdminAPI.runContent(id)
    storeArtifact(cacheKey, fetched)
    if (seq === fetchSeq) html.value = fetched
  } catch (error) {
    if (seq === fetchSeq) loadError.value = extractApiErrorMessage(error)
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

watch(() => [props.show, props.run?.id, props.run?.status] as const, () => { void load() }, { immediate: true })
</script>
