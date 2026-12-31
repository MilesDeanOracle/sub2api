<template>
  <span
    v-for="monitor in monitors"
    :key="monitor.id"
    :data-testid="`pool-monitor-${monitor.id}`"
    :title="monitorLabel(monitor)"
    class="relative mr-1 inline-flex max-w-full items-center gap-1.5 rounded-full border py-1 pl-2.5 pr-4 text-xs font-medium"
    :class="monitor.enabled
      ? 'border-teal-200 bg-teal-50 text-teal-800 dark:border-teal-800 dark:bg-teal-950/50 dark:text-teal-200'
      : 'border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/50 dark:text-amber-200'"
  >
    <span class="h-1.5 w-1.5 shrink-0 rounded-full" :class="monitor.enabled ? 'bg-teal-500' : 'bg-amber-500'" />
    <span class="max-w-56 truncate">{{ monitor.name }} · {{ monitor.primary_model }}</span>
    <span v-if="monitors.length > 1" class="shrink-0 text-[11px] opacity-75">#{{ monitor.id }}</span>
    <span v-if="!monitor.enabled" class="shrink-0">{{ t('resourcePool.monitor.stopped') }}</span>
    <button
      type="button"
      class="absolute -right-1.5 -top-2 flex h-5 w-5 items-center justify-center rounded-full border border-gray-200 bg-white text-gray-500 shadow-sm transition-colors hover:border-red-400 hover:bg-red-50 hover:text-red-600 focus-visible:ring-2 focus-visible:ring-red-400 disabled:opacity-50 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:text-red-400"
      :disabled="!!pending || deleting"
      :aria-label="t('resourcePool.monitor.remove', { name: monitorLabel(monitor) })"
      :title="t('resourcePool.monitor.remove', { name: monitorLabel(monitor) })"
      @click="pending = monitor"
    >
      <Icon name="x" size="xs" :stroke-width="2.5" />
    </button>
  </span>
  <ConfirmDialog
    v-if="pending"
    show
    danger
    :title="t('resourcePool.monitor.removeTitle')"
    :message="t('resourcePool.monitor.removeConfirm', { name: monitorLabel(pending) })"
    :confirm-text="t('common.delete')"
    @cancel="pending = null"
    @confirm="confirmDelete"
  />
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { channelMonitorAPI, type GroupMonitorSummary } from '@/api/admin/channelMonitor'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { Icon } from '@/components/icons'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ monitors: GroupMonitorSummary[] }>()
const emit = defineEmits<{ deleted: [id: number] }>()
const { t } = useI18n()
const appStore = useAppStore()
const pending = ref<GroupMonitorSummary | null>(null)
const deleting = ref(false)

function monitorLabel(monitor: GroupMonitorSummary) {
  return `${monitor.name} · ${monitor.primary_model} (#${monitor.id})`
}

async function confirmDelete() {
  const target = pending.value
  pending.value = null
  if (!target || deleting.value || !props.monitors.some(item => item.id === target.id)) return
  deleting.value = true
  try {
    await channelMonitorAPI.del(target.id)
    appStore.showSuccess(t('admin.channelMonitor.deleteSuccess'))
    emit('deleted', target.id)
  } catch (err) {
    appStore.showError(extractApiErrorMessage(err, t('resourcePool.monitor.removeFailed')))
  } finally {
    deleting.value = false
  }
}
</script>
