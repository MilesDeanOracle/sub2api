<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <button type="button" class="btn btn-primary btn-sm" @click="openCreate">
        <Icon name="plus" size="sm" />
        {{ t('iqTest.admin.targets.create') }}
      </button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        {{ t('iqTest.admin.common.refresh') }}
      </button>
    </div>

    <DataTable :columns="columns" :data="targets" :loading="loading">
      <template #cell-group="{ row }">
        <div class="space-y-1">
          <GroupBadge
            :name="row.group.name || `#${row.group.id}`"
            :platform="row.group.platform"
            :show-rate="false"
          />
          <p v-if="row.display_name" class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('iqTest.admin.targets.displayNameHint', { name: row.display_name }) }}
          </p>
          <p v-if="row.health !== 'ok'" class="text-xs font-medium text-red-600 dark:text-red-400">
            {{ healthLabel(row.health) }}
          </p>
        </div>
      </template>
      <template #cell-api_key="{ row }">
        <div class="text-xs">
          <p class="font-medium text-gray-900 dark:text-white">{{ row.api_key.name || `#${row.api_key.id}` }}</p>
          <p class="mt-0.5 text-gray-500 dark:text-dark-400">
            {{ row.api_key.masked || '—' }}<span v-if="row.api_key.user_email"> · {{ row.api_key.user_email }}</span>
          </p>
        </div>
      </template>
      <template #cell-model_pool="{ row }">
        <div class="space-y-1">
          <div v-for="item in row.model_pool.slice(0, 2)" :key="item.model" class="flex items-center gap-1.5">
            <ModelIcon :model="item.model" size="16px" />
            <span class="max-w-[180px] truncate font-mono text-xs text-gray-800 dark:text-gray-200">{{ item.model }}</span>
            <span class="rounded bg-amber-50 px-1.5 py-0.5 text-[10px] text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">{{ item.reasoning_effort || t('iqTest.defaultEffort') }}</span>
          </div>
          <p v-if="row.model_pool.length > 2" class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('iqTest.admin.targets.moreModels', { count: row.model_pool.length - 2 }) }}
          </p>
        </div>
      </template>
      <template #cell-protocol="{ row }">
        <span class="text-xs">{{ protocolLabel(row.protocol) }}</span>
      </template>
      <template #cell-interval="{ row }">
        <span class="text-xs">{{ intervalText(row) }}</span>
      </template>
      <template #cell-next_run="{ row }">
        <div class="text-xs">
          <p class="tabular-nums">{{ relativeTime(row.next_run_at) }}</p>
          <p v-if="row.last_skip_reason" class="mt-0.5 text-gray-500 dark:text-dark-400">
            {{ t('iqTest.admin.targets.lastSkip', { reason: row.last_skip_reason }) }}
          </p>
        </div>
      </template>
      <template #cell-latest_result="{ row }">
        <button
          v-if="row.latest_run"
          type="button"
          class="inline-flex items-center gap-1.5 text-xs hover:underline"
          @click="openPreview(row)"
        >
          <StatusBadge :status="statusTone(row.latest_run.status)" :label="statusLabel(row.latest_run.status)" />
          <span class="tabular-nums text-gray-500 dark:text-dark-400">{{ formatIqTestTime(row.latest_run.finished_at, locale) }}</span>
          <span v-if="row.latest_run.duration_ms != null" class="tabular-nums text-gray-500 dark:text-dark-400">{{ formatIqTestMs(row.latest_run.duration_ms) }}</span>
        </button>
        <span v-else class="text-xs text-gray-400">—</span>
      </template>
      <template #cell-is_public="{ row }">
        <span class="text-sm">{{ row.is_public ? '✓' : '—' }}</span>
      </template>
      <template #cell-enabled="{ row }">
        <Toggle :model-value="row.enabled" @update:model-value="value => toggleEnabled(row, value)" />
      </template>
      <template #cell-actions="{ row }">
        <div class="flex flex-wrap items-center gap-1.5">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="triggeringId === row.id" @click="trigger(row)">
            {{ t('iqTest.admin.targets.trigger') }}
          </button>
          <button type="button" class="btn btn-secondary btn-sm" @click="openEdit(row)">{{ t('iqTest.admin.common.edit') }}</button>
          <button type="button" class="btn btn-danger btn-sm" @click="askDelete(row)">{{ t('iqTest.admin.common.delete') }}</button>
        </div>
      </template>
      <template #empty>
        <EmptyState :title="t('iqTest.admin.targets.empty')" :description="t('iqTest.admin.targets.emptyDescription')" />
      </template>
    </DataTable>

    <IqTestTargetFormDialog
      :show="showForm"
      :target="editing"
      :targets="targets"
      @close="showForm = false"
      @saved="load"
    />

    <IqTestRunPreviewDialog
      :show="previewRun !== null"
      :run="previewRun"
      @close="previewRun = null"
    />

    <ConfirmDialog
      :show="deleting !== null"
      :title="t('iqTest.admin.targets.deleteTitle')"
      :message="t('iqTest.admin.targets.deleteMessage')"
      :confirm-text="t('iqTest.admin.common.delete')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      :danger="true"
      @confirm="confirmDelete"
      @cancel="deleting = null"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import IqTestTargetFormDialog from './IqTestTargetFormDialog.vue'
import IqTestRunPreviewDialog from './IqTestRunPreviewDialog.vue'
import type { Column } from '@/components/common/types'
import { iqTestAdminAPI, type IqTestRun, type IqTestTarget } from '@/api/admin/iqTest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import { formatIqTestMs, formatIqTestTime } from '@/utils/iqTestFormat'

const { t, locale } = useI18n()
const appStore = useAppStore()

const targets = ref<IqTestTarget[]>([])
const loading = ref(false)
const showForm = ref(false)
const editing = ref<IqTestTarget | null>(null)
const deleting = ref<IqTestTarget | null>(null)
const triggeringId = ref<number | null>(null)
const previewRun = ref<IqTestRun | null>(null)

const columns = computed<Column[]>(() => [
  { key: 'sort_order', label: t('iqTest.admin.targets.sort') },
  { key: 'group', label: t('iqTest.admin.targets.group') },
  { key: 'api_key', label: t('iqTest.admin.targets.apiKey') },
  { key: 'model_pool', label: t('iqTest.admin.targets.modelPool') },
  { key: 'protocol', label: t('iqTest.admin.targets.protocol') },
  { key: 'interval', label: t('iqTest.admin.targets.interval') },
  { key: 'next_run', label: t('iqTest.admin.targets.nextRun') },
  { key: 'latest_result', label: t('iqTest.admin.targets.latestResult') },
  { key: 'is_public', label: t('iqTest.admin.targets.public') },
  { key: 'enabled', label: t('iqTest.admin.targets.enabled') },
  { key: 'actions', label: t('iqTest.admin.common.actions') },
])

function healthLabel(health: string): string {
  return t(`iqTest.admin.targets.health.${health}`)
}
function protocolLabel(protocol: string): string {
  if (protocol === 'responses') return 'Responses'
  if (protocol === 'anthropic_messages') return 'Messages'
  return 'Chat'
}
function intervalText(target: IqTestTarget): string {
  let text = t('iqTest.admin.targets.intervalEvery', { minutes: target.interval_minutes })
  if (target.jitter_seconds > 0) {
    text += ` ${t('iqTest.admin.targets.intervalJitter', { minutes: Math.round(target.jitter_seconds / 60) })}`
  }
  if (target.active_start_hour !== null && target.active_end_hour !== null) {
    text += ` ${t('iqTest.admin.targets.activeHours', { start: target.active_start_hour, end: target.active_end_hour })}`
  }
  if (target.traffic_gate_minutes > 0) {
    text += ` ${t('iqTest.admin.targets.trafficGate', { minutes: target.traffic_gate_minutes })}`
  }
  return text
}
function relativeTime(value: string | null): string {
  if (!value) return '—'
  const diff = new Date(value).getTime() - Date.now()
  if (Number.isNaN(diff)) return '—'
  if (diff <= 0) return t('iqTest.admin.targets.relativeSoon')
  if (diff < 60_000) return t('iqTest.admin.targets.relativeSeconds', { seconds: Math.ceil(diff / 1000) })
  return t('iqTest.admin.targets.relativeMinutes', { minutes: Math.ceil(diff / 60_000) })
}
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
    targets.value = await iqTestAdminAPI.listTargets()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  showForm.value = true
}
function openEdit(target: IqTestTarget) {
  editing.value = target
  showForm.value = true
}
function askDelete(target: IqTestTarget) {
  deleting.value = target
}
async function confirmDelete() {
  if (!deleting.value) return
  const target = deleting.value
  deleting.value = null
  try {
    await iqTestAdminAPI.deleteTarget(target.id)
    appStore.showSuccess(t('iqTest.admin.runs.deletedSuccess'))
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}
async function toggleEnabled(target: IqTestTarget, value: boolean) {
  try {
    const updated = await iqTestAdminAPI.setTargetEnabled(target.id, value)
    const index = targets.value.findIndex(item => item.id === target.id)
    if (index !== -1) targets.value[index] = updated
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}
async function trigger(target: IqTestTarget) {
  triggeringId.value = target.id
  try {
    await iqTestAdminAPI.triggerTarget(target.id)
    appStore.showSuccess(t('iqTest.admin.targets.triggerQueued'))
    await load()
  } catch (error) {
    if (extractApiErrorCode(error) === 'IQ_TEST_RUN_ACTIVE') appStore.showWarning(t('iqTest.admin.targets.triggerActive'))
    else appStore.showError(extractApiErrorMessage(error))
  } finally {
    triggeringId.value = null
  }
}
async function openPreview(target: IqTestTarget) {
  if (!target.latest_run) return
  try {
    const page = await iqTestAdminAPI.listRuns({ target_id: target.id, page: 1, page_size: 1 })
    previewRun.value = page.items[0] || null
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

onMounted(load)
</script>
