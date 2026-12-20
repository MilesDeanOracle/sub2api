<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-3">
      <div class="w-full sm:w-48">
        <Select :model-value="filters.target_id" :options="targetOptions" :aria-label="t('iqTest.admin.runs.target')" @update:model-value="onFilterChange('target_id', $event)" />
      </div>
      <div class="w-full sm:w-40">
        <Select :model-value="filters.status" :options="statusOptions" :aria-label="t('iqTest.admin.runs.status')" @update:model-value="onFilterChange('status', $event)" />
      </div>
      <div class="w-full sm:w-40">
        <Select :model-value="filters.trigger_type" :options="triggerOptions" :aria-label="t('iqTest.admin.runs.trigger')" @update:model-value="onFilterChange('trigger_type', $event)" />
      </div>
      <button type="button" class="btn btn-secondary btn-sm ml-auto" :disabled="loading" @click="load">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        {{ t('iqTest.admin.common.refresh') }}
      </button>
    </div>

    <DataTable :columns="columns" :data="runs" :loading="loading">
      <template #cell-thumb="{ row }">
        <button
          v-if="row.status === 'succeeded'"
          type="button"
          class="block h-12 w-12 overflow-hidden rounded-lg bg-gray-100 ring-1 ring-inset ring-gray-200 transition-shadow hover:ring-primary-400 dark:bg-dark-900 dark:ring-dark-700"
          :title="t('iqTest.admin.runs.preview')"
          @click="previewRun = row"
        >
          <IqTestRunThumb :run="row" class="h-full w-full" />
        </button>
        <div v-else class="h-12 w-12 overflow-hidden rounded-lg bg-gray-100 ring-1 ring-inset ring-gray-200 dark:bg-dark-900 dark:ring-dark-700">
          <IqTestRunThumb :run="row" class="h-full w-full" />
        </div>
      </template>
      <template #cell-time="{ row }">
        <span class="text-xs tabular-nums">{{ formatIqTestTime(row.finished_at || row.queued_at, locale) }}</span>
      </template>
      <template #cell-group_name="{ row }">
        <span class="text-xs">{{ row.group_name || `#${row.target_id}` }}</span>
      </template>
      <template #cell-account="{ row }">
        <div v-if="row.account_id" class="flex min-w-0 items-center gap-1.5 whitespace-nowrap text-xs">
          <span class="max-w-[180px] truncate font-medium text-gray-900 dark:text-white" :title="row.account_name || `#${row.account_id}`">{{ row.account_name || `#${row.account_id}` }}</span>
          <span class="flex-shrink-0 font-mono text-[10px] text-gray-400">#{{ row.account_id }}</span>
          <span
            v-if="row.account_degraded"
            class="flex-shrink-0 rounded bg-red-50 px-1.5 py-0.5 text-[10px] font-medium leading-none text-red-600 ring-1 ring-inset ring-red-200 dark:bg-red-950/40 dark:text-red-300 dark:ring-red-900/60"
          >{{ t('iqTest.admin.runs.degraded') }}</span>
        </div>
        <span v-else class="text-xs text-gray-400">—</span>
      </template>
      <template #cell-model="{ row }">
        <div class="flex items-center gap-1.5">
          <ModelIcon :model="row.model" size="16px" />
          <span class="max-w-[160px] truncate font-mono text-xs">{{ row.model }}</span>
          <span v-if="row.reasoning_effort" class="rounded bg-amber-50 px-1.5 py-0.5 text-[10px] text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">{{ row.reasoning_effort }}</span>
        </div>
      </template>
      <template #cell-status="{ row }">
        <div :title="row.error_code ? `${row.error_code}: ${row.error_message}` : undefined">
          <StatusBadge :status="statusTone(row.status)" :label="statusLabel(row.status)" />
        </div>
      </template>
      <template #cell-first_text_ms="{ row }">
        <span class="text-xs tabular-nums">{{ formatIqTestMs(row.first_text_ms) }}</span>
      </template>
      <template #cell-duration_ms="{ row }">
        <span class="text-xs tabular-nums">{{ formatIqTestMs(row.duration_ms) }}</span>
      </template>
      <template #cell-output_tokens="{ row }">
        <span class="text-xs tabular-nums">{{ row.output_tokens ?? '—' }}</span>
      </template>
      <template #cell-tps="{ row }">
        <span class="text-xs tabular-nums">{{ row.tps != null ? row.tps.toFixed(1) : '—' }}</span>
      </template>
      <template #cell-trigger_type="{ row }">
        <span class="text-xs">{{ row.trigger_type === 'manual' ? t('iqTest.admin.runs.triggerManual') : t('iqTest.admin.runs.triggerScheduled') }}</span>
      </template>
      <template #cell-marks="{ row }">
        <div class="flex items-center gap-1 text-xs">
          <span v-if="row.pinned" class="rounded bg-primary-50 px-1.5 py-0.5 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">★ {{ t('iqTest.admin.runs.pinned') }}</span>
          <span v-else class="text-gray-400">—</span>
        </div>
      </template>
      <template #cell-actions="{ row }">
        <div class="flex flex-wrap items-center gap-1.5">
          <button type="button" class="btn btn-secondary btn-sm" @click="previewRun = row">{{ t('iqTest.admin.runs.preview') }}</button>
          <template v-if="row.status === 'succeeded'">
            <button v-if="!row.hidden" type="button" class="btn btn-secondary btn-sm" @click="togglePin(row)">
              {{ row.pinned ? t('iqTest.admin.runs.unpin') : t('iqTest.admin.runs.pin') }}
            </button>
          </template>
          <button
            v-if="row.account_id"
            type="button"
            data-iq-tip-trigger
            class="btn btn-secondary btn-sm"
            :disabled="tipSubmitting && tipRowId === row.id"
            @click.stop="openPriorityTip(row, 'degrade', $event)"
          >
            {{ t('iqTest.admin.runs.degrade') }}
          </button>
          <button
            v-if="row.account_id && row.account_degraded"
            type="button"
            data-iq-tip-trigger
            class="btn btn-secondary btn-sm"
            :disabled="tipSubmitting && tipRowId === row.id"
            @click.stop="openPriorityTip(row, 'restore', $event)"
          >
            {{ t('iqTest.admin.runs.restore') }}
          </button>
          <button type="button" class="btn btn-danger btn-sm" :disabled="row.status === 'running'" :title="row.status === 'running' ? t('iqTest.admin.runs.deleteRunning') : undefined" @click="askDelete(row)">
            {{ t('iqTest.admin.common.delete') }}
          </button>
        </div>
      </template>
      <template #empty>
        <EmptyState :title="t('iqTest.admin.runs.empty')" />
      </template>
    </DataTable>

    <Pagination
      v-if="total > 0"
      :page="page"
      :total="total"
      :page-size="pageSize"
      @update:page="onPageChange"
      @update:pageSize="onPageSizeChange"
    />

    <IqTestRunPreviewDialog :show="previewRun !== null" :run="previewRun" @close="previewRun = null" />

    <ConfirmDialog
      :show="deleting !== null"
      :title="t('iqTest.admin.runs.deleteTitle')"
      :message="t('iqTest.admin.runs.deleteMessage')"
      :confirm-text="t('iqTest.admin.common.delete')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      :danger="true"
      @confirm="confirmDelete"
      @cancel="deleting = null"
    />

    <Teleport to="body">
      <div
        v-if="tipMode && tipRow"
        ref="tipEl"
        role="dialog"
        :aria-label="tipMode === 'degrade' ? t('iqTest.admin.runs.degradeTipTitle') : t('iqTest.admin.runs.restoreTipTitle')"
        class="fixed z-[100] w-64 rounded-xl border border-gray-200 bg-white p-3 shadow-xl dark:border-dark-700 dark:bg-dark-800"
        :style="{ left: `${tipPosition.left}px`, top: `${tipPosition.top}px` }"
      >
        <p class="text-xs font-semibold text-gray-900 dark:text-white">
          {{ tipMode === 'degrade' ? t('iqTest.admin.runs.degradeTipTitle') : t('iqTest.admin.runs.restoreTipTitle') }}
        </p>
        <p class="mt-1 truncate text-[11px] text-gray-500 dark:text-dark-400">
          {{ tipRow.account_name || `#${tipRow.account_id}` }} <span class="font-mono">#{{ tipRow.account_id }}</span>
        </p>
        <label class="input-label mb-1 mt-2.5 block text-xs" for="iq-priority-tip-input">
          {{ tipMode === 'degrade' ? t('iqTest.admin.runs.degradeIncrementLabel') : t('iqTest.admin.runs.restorePriorityLabel') }}
        </label>
        <input
          id="iq-priority-tip-input"
          ref="tipInputEl"
          v-model="tipValue"
          type="number"
          class="input w-full"
          :min="tipMode === 'degrade' ? 1 : 0"
          :max="tipMode === 'degrade' ? 10000 : 100000"
          step="1"
          @input="tipSubmitError = ''"
          @keydown.enter.prevent="submitPriorityTip"
          @keydown.escape.stop="closePriorityTip"
        >
        <p v-if="tipSubmitError" class="mt-1.5 text-[11px] text-red-600 dark:text-red-400">{{ tipSubmitError }}</p>
        <p v-else-if="tipValidationError" class="mt-1.5 text-[11px] text-red-600 dark:text-red-400">{{ tipValidationError }}</p>
        <p v-else class="mt-1.5 text-[11px] leading-4 text-gray-500 dark:text-dark-400">
          {{ tipMode === 'degrade' ? t('iqTest.admin.runs.degradeIncrementHint') : t('iqTest.admin.runs.restorePriorityHint') }}
        </p>
        <div class="mt-3 flex justify-end gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="tipSubmitting" @click="closePriorityTip">
            {{ t('iqTest.admin.common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="tipSubmitting || !tipInputValid" @click="submitPriorityTip">
            {{ tipSubmitting ? t('iqTest.admin.common.saving') : t('iqTest.admin.common.confirm') }}
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'
import IqTestRunPreviewDialog from './IqTestRunPreviewDialog.vue'
import IqTestRunThumb from './IqTestRunThumb.vue'
import { iqTestAdminAPI, type IqTestRun, type IqTestTarget } from '@/api/admin/iqTest'
import { useAppStore } from '@/stores/app'
import { getPersistedPageSize, setPersistedPageSize } from '@/composables/usePersistedPageSize'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatIqTestMs, formatIqTestTime } from '@/utils/iqTestFormat'

const { t, locale } = useI18n()
const appStore = useAppStore()

const runs = ref<IqTestRun[]>([])
const targets = ref<IqTestTarget[]>([])
const loading = ref(false)
const page = ref(1)
const pageSize = ref(getPersistedPageSize())
const total = ref(0)
const previewRun = ref<IqTestRun | null>(null)
const deleting = ref<IqTestRun | null>(null)

type PriorityTipMode = 'degrade' | 'restore'
const tipMode = ref<PriorityTipMode | null>(null)
const tipRow = ref<IqTestRun | null>(null)
const tipValue = ref<number | string>('')
const tipPosition = reactive({ left: 0, top: 0 })
const tipEl = ref<HTMLElement | null>(null)
const tipInputEl = ref<HTMLInputElement | null>(null)
const tipSubmitting = ref(false)
const tipSubmitError = ref('')
const tipRowId = computed(() => tipRow.value?.id ?? null)
const tipNumber = computed(() => {
  const raw = tipValue.value
  if (raw === '' || raw === null || raw === undefined) return Number.NaN
  return Number(raw)
})
const tipValidationError = computed(() => {
  if (!tipMode.value || tipValue.value === '' || tipValue.value === null) return ''
  const value = tipNumber.value
  if (!Number.isInteger(value)) return t('iqTest.admin.runs.priorityInvalid')
  if (tipMode.value === 'degrade') {
    if (value < 1 || value > 10000) return t('iqTest.admin.runs.degradeIncrementRange')
  } else if (value < 0 || value > 100000) {
    return t('iqTest.admin.runs.restorePriorityRange')
  }
  return ''
})
const tipInputValid = computed(() => {
  if (!tipMode.value || tipValue.value === '' || tipValue.value === null) return false
  const value = tipNumber.value
  if (!Number.isInteger(value) || tipValidationError.value) return false
  return tipMode.value === 'degrade' ? value >= 1 && value <= 10000 : value >= 0 && value <= 100000
})

const filters = reactive({
  target_id: '' as string | number,
  status: '',
  trigger_type: '',
})

const columns = computed<Column[]>(() => [
  { key: 'thumb', label: t('iqTest.admin.runs.artwork') },
  { key: 'time', label: t('iqTest.admin.runs.time') },
  { key: 'group_name', label: t('iqTest.admin.runs.target') },
  { key: 'account', label: t('iqTest.admin.runs.account') },
  { key: 'model', label: t('iqTest.admin.runs.model') },
  { key: 'status', label: t('iqTest.admin.runs.status') },
  { key: 'first_text_ms', label: t('iqTest.admin.runs.firstText') },
  { key: 'duration_ms', label: t('iqTest.admin.runs.duration') },
  { key: 'output_tokens', label: t('iqTest.admin.runs.outputTokens') },
  { key: 'tps', label: t('iqTest.admin.runs.tps') },
  { key: 'trigger_type', label: t('iqTest.admin.runs.trigger') },
  { key: 'marks', label: t('iqTest.admin.runs.marks') },
  { key: 'actions', label: t('iqTest.admin.common.actions') },
])

const targetOptions = computed(() => [
  { value: '', label: t('iqTest.admin.runs.allTargets') },
  ...targets.value.map(item => ({ value: item.id, label: item.display_name || item.group.name || `#${item.id}` })),
])
const statusOptions = computed(() => [
  { value: '', label: t('iqTest.admin.runs.allStatuses') },
  ...['queued', 'running', 'succeeded', 'failed', 'cancelled'].map(status => ({ value: status, label: statusLabel(status) })),
])
const triggerOptions = computed(() => [
  { value: '', label: t('iqTest.admin.runs.allTriggers') },
  { value: 'scheduled', label: t('iqTest.admin.runs.triggerScheduled') },
  { value: 'manual', label: t('iqTest.admin.runs.triggerManual') },
])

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
function statusTone(status: string): string {
  if (status === 'succeeded') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'running' || status === 'queued') return 'warning'
  return 'default'
}

async function load() {
  loading.value = true
  try {
    const params: Record<string, string | number> = { page: page.value, page_size: pageSize.value }
    if (filters.target_id) params.target_id = Number(filters.target_id)
    if (filters.status) params.status = filters.status
    if (filters.trigger_type) params.trigger_type = filters.trigger_type
    const result = await iqTestAdminAPI.listRuns(params)
    runs.value = result.items || []
    total.value = result.total || 0
    if (previewRun.value) {
      const updated = runs.value.find(item => item.id === previewRun.value?.id)
      if (updated) previewRun.value = updated
    }
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    loading.value = false
  }
}

async function loadTargets() {
  try {
    targets.value = await iqTestAdminAPI.listTargets()
  } catch {
    targets.value = []
  }
}

function onFilterChange(key: 'target_id' | 'status' | 'trigger_type', value: string | number | boolean | null) {
  if (key === 'target_id') filters.target_id = value === '' || value == null ? '' : Number(value)
  else filters[key] = value == null ? '' : String(value)
  page.value = 1
  void load()
}
function onPageChange(next: number) {
  page.value = next
  void load()
}
function onPageSizeChange(size: number) {
  pageSize.value = size
  setPersistedPageSize(size)
  page.value = 1
  void load()
}

async function togglePin(row: IqTestRun) {
  try {
    await iqTestAdminAPI.pinRun(row.target_id, row.pinned ? null : row.id)
    appStore.showSuccess(row.pinned ? t('iqTest.admin.runs.unpinnedSuccess') : t('iqTest.admin.runs.pinnedSuccess'))
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('iqTest.admin.runs.pinFailed')))
  }
}
async function openPriorityTip(row: IqTestRun, mode: PriorityTipMode, event: MouseEvent) {
  if (!row.account_id) return
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const width = 256
  const estimatedHeight = 210
  const left = Math.min(Math.max(8, rect.right - width), Math.max(8, window.innerWidth - width - 8))
  let top = rect.bottom + 8
  if (top + estimatedHeight > window.innerHeight - 8) {
    top = Math.max(8, rect.top - estimatedHeight - 8)
  }
  tipPosition.left = left
  tipPosition.top = top
  tipMode.value = mode
  tipRow.value = row
  tipValue.value = mode === 'degrade' ? 20 : ''
  tipSubmitError.value = ''
  tipSubmitting.value = false
  await nextTick()
  tipInputEl.value?.focus()
  tipInputEl.value?.select()
}

function closePriorityTip() {
  if (tipSubmitting.value) return
  tipMode.value = null
  tipRow.value = null
  tipValue.value = ''
  tipSubmitError.value = ''
}

async function submitPriorityTip() {
  if (!tipRow.value || !tipMode.value || !tipInputValid.value || tipSubmitting.value) return
  const row = tipRow.value
  const mode = tipMode.value
  const value = tipNumber.value
  tipSubmitting.value = true
  tipSubmitError.value = ''
  try {
    if (mode === 'degrade') {
      await iqTestAdminAPI.degradeRun(row.id, value)
      appStore.showSuccess(t('iqTest.admin.runs.degradeSuccess', { increment: value }))
    } else {
      await iqTestAdminAPI.restoreRun(row.id, value)
      appStore.showSuccess(t('iqTest.admin.runs.restoreSuccess', { priority: value }))
    }
    tipSubmitting.value = false
    closePriorityTip()
    await load()
  } catch (error) {
    tipSubmitError.value = extractApiErrorMessage(error, mode === 'degrade' ? t('iqTest.admin.runs.degradeFailed') : t('iqTest.admin.runs.restoreFailed'))
  } finally {
    tipSubmitting.value = false
  }
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!tipMode.value) return
  const target = event.target as HTMLElement | null
  if (target && (tipEl.value?.contains(target) || target.closest?.('[data-iq-tip-trigger]'))) return
  closePriorityTip()
}
function onDocumentKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && tipMode.value) closePriorityTip()
}
function onViewportChange() {
  if (tipMode.value) closePriorityTip()
}
function askDelete(row: IqTestRun) {
  deleting.value = row
}
async function confirmDelete() {
  if (!deleting.value) return
  const row = deleting.value
  deleting.value = null
  try {
    await iqTestAdminAPI.deleteRun(row.id)
    appStore.showSuccess(t('iqTest.admin.runs.deletedSuccess'))
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

let pollTimer: ReturnType<typeof setInterval> | undefined
onMounted(async () => {
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeyDown)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
  await Promise.all([load(), loadTargets()])
  pollTimer = setInterval(() => {
    if (document.hidden) return
    if (runs.value.some(run => run.status === 'running' || run.status === 'queued')) void load()
  }, 10_000)
})
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeyDown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})
</script>
