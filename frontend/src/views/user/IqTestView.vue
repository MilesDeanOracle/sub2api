<template>
  <AppLayout>
    <div class="space-y-5">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h1 class="text-xl font-semibold tracking-tight text-gray-900 dark:text-white">{{ t('iqTest.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('iqTest.description') }}</p>
        </div>
        <button type="button" class="btn btn-secondary w-full sm:w-auto" :disabled="loading" @click="loadOverview">
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
          {{ t('iqTest.refresh') }}
        </button>
      </div>

      <IqTestPromptCard
        v-if="overview"
        :prompt="overview.prompt"
        :testing="overview.testing"
        :last-completed-at="overview.last_completed_at"
      />

      <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('iqTest.artworkHistory') }}</h2>
          <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.artworkHistoryHint') }}</p>
        </div>
        <div class="w-full sm:w-56">
          <Select
            :model-value="selectedGroup"
            :options="groupOptions"
            :aria-label="t('iqTest.allGroups')"
            @update:model-value="onGroupChange"
          />
        </div>
      </div>

      <div v-if="loading && !overview" class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <div v-for="i in 6" :key="i" class="rounded-2xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-800">
          <Skeleton width="55%" height="18px" />
          <Skeleton class="mt-2" width="35%" height="12px" />
          <Skeleton class="mt-3" height="220px" />
          <Skeleton class="mt-3" width="70%" height="12px" />
        </div>
      </div>

      <div v-else-if="overview && overview.groups.length === 0" class="rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800">
        <EmptyState :title="t('iqTest.emptyTitle')" :description="t('iqTest.emptyDescription')" />
      </div>

      <div v-else-if="visibleGroups.length === 0" class="rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800">
        <EmptyState :title="t('iqTest.emptyTitle')" :description="t('iqTest.emptyDescription')" />
      </div>

      <div v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <IqTestArtworkCard
          v-for="group in visibleGroups"
          :key="group.target_id"
          :group="group"
          @open-history="openHistory(group)"
        />
      </div>
    </div>

    <IqTestHistoryDialog
      :show="historyGroup !== null"
      :group="historyGroup"
      @close="historyGroup = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Select from '@/components/common/Select.vue'
import Skeleton from '@/components/common/Skeleton.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import IqTestPromptCard from '@/components/iqTest/IqTestPromptCard.vue'
import IqTestArtworkCard from '@/components/iqTest/IqTestArtworkCard.vue'
import IqTestHistoryDialog from '@/components/iqTest/IqTestHistoryDialog.vue'
import { iqTestAPI, type IqTestOverview, type IqTestOverviewGroup } from '@/api/iqTest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { useAutoRefresh } from '@/composables/useAutoRefresh'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()

const overview = ref<IqTestOverview | null>(null)
const loading = ref(false)
const historyGroup = ref<IqTestOverviewGroup | null>(null)

const selectedGroup = computed(() => {
  const raw = route.query.group
  const id = Number(Array.isArray(raw) ? raw[0] : raw)
  return Number.isFinite(id) && id > 0 ? id : ''
})

const groupOptions = computed(() => [
  { label: t('iqTest.allGroups'), value: '' },
  ...(overview.value?.groups || []).map(group => ({ label: group.name, value: group.target_id })),
])

const visibleGroups = computed(() => {
  const groups = overview.value?.groups || []
  if (!selectedGroup.value) return groups
  return groups.filter(group => group.target_id === selectedGroup.value)
})

async function loadOverview() {
  if (loading.value) return
  loading.value = true
  try {
    overview.value = await iqTestAPI.overview()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('iqTest.loadFailed')))
  } finally {
    loading.value = false
  }
}

function onGroupChange(value: string | number | boolean | null) {
  const next = value === '' || value === null ? undefined : String(value)
  void router.replace({ query: { ...route.query, group: next } })
}

function openHistory(group: IqTestOverviewGroup) {
  historyGroup.value = group
}

const { enabled, setEnabled, start, resetCountdown } = useAutoRefresh({
  storageKey: 'iq-test-auto-refresh',
  intervals: [60],
  defaultInterval: 60,
  defaultEnabled: true,
  shouldPause: () => document.hidden,
  onRefresh: () => loadOverview(),
})

function onVisibilityChange() {
  if (!document.hidden) {
    resetCountdown()
    void loadOverview()
  }
}

onMounted(() => {
  void loadOverview()
  if (!enabled.value) setEnabled(true)
  else start()
  document.addEventListener('visibilitychange', onVisibilityChange)
})

onUnmounted(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
})

watch(selectedGroup, () => {
  if (historyGroup.value) historyGroup.value = null
})
</script>
