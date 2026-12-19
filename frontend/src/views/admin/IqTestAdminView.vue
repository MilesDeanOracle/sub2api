<template>
  <AppLayout>
    <div class="w-full min-w-0 space-y-6 pb-8">
      <header class="page-header mb-0 rounded-3xl bg-white p-5 shadow-sm ring-1 ring-gray-900/5 dark:bg-dark-800 dark:ring-dark-700 sm:p-6">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="min-w-0">
            <h1 class="page-title flex items-center gap-2 text-xl font-black text-gray-900 dark:text-white">
              <span class="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-primary-50 text-primary-500 dark:bg-primary-900/30 dark:text-primary-400">
                <Icon name="beaker" size="sm" />
              </span>
              {{ t('iqTest.admin.title') }}
            </h1>
            <p class="page-description mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('iqTest.admin.description') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2 text-xs">
            <span class="rounded-full px-2.5 py-1 font-medium" :class="statusBadgeClass">{{ featureStatusLabel }}</span>
            <span class="rounded-full px-2.5 py-1 font-medium" :class="status?.scheduler_enabled ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'">
              {{ status?.scheduler_enabled ? t('iqTest.admin.status.schedulerRunning') : t('iqTest.admin.status.schedulerPaused') }}
            </span>
            <span class="rounded-full bg-gray-100 px-2.5 py-1 tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              {{ t('iqTest.admin.status.running', { running: status?.running ?? 0, max: status?.max_concurrency ?? 2 }) }}
            </span>
            <span class="rounded-full bg-gray-100 px-2.5 py-1 tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              {{ t('iqTest.admin.status.queued', { queued: status?.queued ?? 0 }) }}
            </span>
            <button type="button" class="btn btn-secondary btn-sm" @click="showTriggerAll = true">
              {{ t('iqTest.admin.status.triggerAll') }}
            </button>
          </div>
        </div>

        <div class="mt-4 border-t border-gray-100 pt-4 dark:border-dark-700">
          <div class="tabs inline-flex w-full max-w-2xl flex-wrap sm:w-auto" role="tablist">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              role="tab"
              class="tab flex-1 sm:flex-none"
              :class="activeTab === tab.key ? 'tab-active' : ''"
              :aria-selected="activeTab === tab.key"
              @click="switchTab(tab.key)"
            >
              {{ t(`iqTest.admin.tabs.${tab.key}`) }}
            </button>
          </div>
        </div>
      </header>

      <IqTestTargetsTab v-if="activeTab === 'targets'" />
      <IqTestRunsTab v-else-if="activeTab === 'runs'" />
      <IqTestPromptTab v-else-if="activeTab === 'prompt'" @dirty-change="promptDirty = $event" />
      <IqTestConfigTab v-else @cleaned="onCleaned" />
    </div>

    <ConfirmDialog
      :show="showTriggerAll"
      :title="t('iqTest.admin.status.triggerAllTitle')"
      :message="t('iqTest.admin.status.triggerAllMessage')"
      :confirm-text="t('iqTest.admin.status.triggerAll')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      @confirm="triggerAll"
      @cancel="showTriggerAll = false"
    />

    <ConfirmDialog
      :show="pendingTab !== null"
      :title="t('iqTest.admin.prompt.unsavedTitle')"
      :message="t('iqTest.admin.prompt.unsavedMessage')"
      :confirm-text="t('iqTest.admin.common.confirm')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      :danger="true"
      @confirm="confirmSwitchTab"
      @cancel="pendingTab = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import IqTestTargetsTab from '@/components/admin/iqTest/IqTestTargetsTab.vue'
import IqTestRunsTab from '@/components/admin/iqTest/IqTestRunsTab.vue'
import IqTestPromptTab from '@/components/admin/iqTest/IqTestPromptTab.vue'
import IqTestConfigTab from '@/components/admin/iqTest/IqTestConfigTab.vue'
import { iqTestAdminAPI, type IqTestStatus } from '@/api/admin/iqTest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()

const tabs = [
  { key: 'targets' },
  { key: 'runs' },
  { key: 'prompt' },
  { key: 'config' },
] as const
type TabKey = typeof tabs[number]['key']

const activeTab = computed<TabKey>(() => {
  const raw = Array.isArray(route.query.tab) ? route.query.tab[0] : route.query.tab
  return tabs.some(tab => tab.key === raw) ? (raw as TabKey) : 'targets'
})
const promptDirty = ref(false)
const pendingTab = ref<TabKey | null>(null)
const status = ref<IqTestStatus | null>(null)
const showTriggerAll = ref(false)

const featureStatusLabel = computed(() => {
  const settings = appStore.cachedPublicSettings
  if (!settings?.iq_test_enabled) return t('iqTest.admin.status.closed')
  return settings.iq_test_visibility === 'all' ? t('iqTest.admin.status.openAll') : t('iqTest.admin.status.adminOnly')
})
const statusBadgeClass = computed(() => {
  const settings = appStore.cachedPublicSettings
  if (!settings?.iq_test_enabled) return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  if (settings.iq_test_visibility === 'all') return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
  return 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
})

function switchTab(tab: TabKey) {
  if (tab === activeTab.value) return
  if (activeTab.value === 'prompt' && promptDirty.value) {
    pendingTab.value = tab
    return
  }
  void router.replace({ query: { ...route.query, tab } })
}

function confirmSwitchTab() {
  const tab = pendingTab.value
  pendingTab.value = null
  promptDirty.value = false
  if (tab) void router.replace({ query: { ...route.query, tab } })
}

async function loadStatus() {
  try {
    status.value = await iqTestAdminAPI.status()
  } catch {
    // Header status is best-effort; the active tab reports its own errors.
  }
}

async function triggerAll() {
  showTriggerAll.value = false
  try {
    const result = await iqTestAdminAPI.triggerAll()
    appStore.showSuccess(t('iqTest.admin.status.triggerAllQueued', { queued: result.queued, skipped: result.skipped }))
    await loadStatus()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

function onCleaned() {
  void loadStatus()
}

function onVisibility() {
  if (!document.hidden) void loadStatus()
}

let pollTimer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  void loadStatus()
  pollTimer = setInterval(() => {
    if (!document.hidden) void loadStatus()
  }, 10_000)
  document.addEventListener('visibilitychange', onVisibility)
})
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  document.removeEventListener('visibilitychange', onVisibility)
})
</script>
