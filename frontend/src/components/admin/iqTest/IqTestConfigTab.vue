<template>
  <div class="space-y-4">
    <form id="iq-test-config-form" class="space-y-4" @submit.prevent="save">
      <section class="card space-y-4 p-5">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.config.sectionOpen') }}</h3>
        <div class="flex items-center gap-3">
          <Toggle v-model="form.feature_enabled" />
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('iqTest.admin.config.featureEnabled') }}</span>
        </div>
        <div class="max-w-sm">
          <label class="input-label mb-1.5 block">{{ t('iqTest.admin.config.visibility') }}</label>
          <Select
            :model-value="form.visibility"
            :options="visibilityOptions"
            :aria-label="t('iqTest.admin.config.visibility')"
            @update:model-value="value => form.visibility = value === 'all' ? 'all' : 'admin'"
          />
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.openHint') }}</p>
      </section>

      <section class="card space-y-4 p-5">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.config.sectionSchedule') }}</h3>
        <div class="flex items-center gap-3">
          <Toggle v-model="form.scheduler_enabled" />
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('iqTest.admin.config.schedulerEnabled') }}</span>
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.schedulerHint') }}</p>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-concurrency">{{ t('iqTest.admin.config.maxConcurrency') }}</label>
            <input id="iq-config-concurrency" v-model.number="form.max_concurrency" type="number" min="1" max="4" class="input w-full">
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-timeout">{{ t('iqTest.admin.config.timeout') }}</label>
            <input id="iq-config-timeout" v-model.number="form.run_timeout_seconds" type="number" min="60" max="1800" class="input w-full">
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-retries">{{ t('iqTest.admin.config.failureRetries') }}</label>
            <input id="iq-config-retries" v-model.number="form.max_retries" type="number" min="0" max="10" class="input w-full">
            <p v-if="maxRetriesError" class="input-error-text mt-1">{{ maxRetriesError }}</p>
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-max-output">{{ t('iqTest.admin.config.maxOutputTokens') }}</label>
            <input id="iq-config-max-output" v-model.number="form.max_output_tokens" type="number" min="1024" max="131072" class="input w-full">
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-history">{{ t('iqTest.admin.config.historyLimit') }}</label>
            <input id="iq-config-history" v-model.number="form.public_history_limit" type="number" min="1" max="100" class="input w-full">
          </div>
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.failureRetriesHint') }}</p>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.maxOutputTokensHint') }}</p>
        <div>
          <label class="input-label mb-1.5 block" for="iq-config-base-url">{{ t('iqTest.admin.config.baseUrlOverride') }}</label>
          <input
            id="iq-config-base-url"
            v-model="form.base_url_override"
            type="text"
            class="input w-full font-mono text-sm"
            :placeholder="t('iqTest.admin.config.baseUrlOverridePlaceholder', { url: baseline?.resolved_base_url || 'https://api.example.com' })"
          >
          <p class="input-hint mt-1">
            <span v-if="baseline?.resolved_base_url_source">
              {{ t('iqTest.admin.config.baseUrlSource', { source: sourceLabel(baseline.resolved_base_url_source) }) }} ·
            </span>
            {{ t('iqTest.admin.config.baseUrlHint') }}
          </p>
        </div>
      </section>

      <section class="card space-y-4 p-5">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.config.sectionCleanup') }}</h3>
        <div class="flex items-center gap-3">
          <Toggle v-model="form.cleanup.enabled" />
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('iqTest.admin.config.cleanupEnabled') }}</span>
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.cleanupEnabledHint') }}</span>
        </div>
        <div class="flex flex-wrap items-end gap-2">
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-cleanup-interval">{{ t('iqTest.admin.config.cleanupInterval') }}</label>
            <div class="flex items-center gap-2">
              <span class="text-sm text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.config.cleanupIntervalPrefix') }}</span>
              <input id="iq-config-cleanup-interval" v-model.number="form.cleanup.interval_hours" type="number" min="1" max="720" class="input w-24">
              <span class="text-sm text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.config.cleanupIntervalSuffix') }}</span>
            </div>
          </div>
          <div class="flex gap-1.5">
            <button type="button" class="btn btn-secondary btn-sm" @click="form.cleanup.interval_hours = 1">{{ t('iqTest.admin.config.cleanupEveryHour') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" @click="form.cleanup.interval_hours = 24">{{ t('iqTest.admin.config.cleanupEveryDay') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" @click="form.cleanup.interval_hours = 168">{{ t('iqTest.admin.config.cleanupEveryWeek') }}</button>
          </div>
        </div>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-retention-days">{{ t('iqTest.admin.config.retentionDays') }}</label>
            <div class="flex items-center gap-2">
              <input id="iq-config-retention-days" v-model.number="form.cleanup.retention_days" type="number" min="1" max="3650" class="input w-24">
              <span class="text-sm text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.config.retentionDaysSuffix') }}</span>
            </div>
            <p class="input-hint mt-1">{{ t('iqTest.admin.config.retentionDaysHint') }}</p>
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-failed-days">{{ t('iqTest.admin.config.failedRetentionDays') }}</label>
            <div class="flex items-center gap-2">
              <input id="iq-config-failed-days" v-model.number="form.cleanup.failed_retention_days" type="number" min="1" max="3650" class="input w-24">
              <span class="text-sm text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.config.failedRetentionDaysSuffix') }}</span>
            </div>
            <p v-if="failedRetentionError" class="input-error-text mt-1">{{ failedRetentionError }}</p>
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-config-per-target">{{ t('iqTest.admin.config.retentionPerTarget') }}</label>
            <div class="flex items-center gap-2">
              <input id="iq-config-per-target" v-model.number="form.cleanup.retention_per_target" type="number" min="0" max="1000" class="input w-24">
              <span class="text-sm text-gray-600 dark:text-gray-300">{{ t('iqTest.admin.config.cleanupCount') }}</span>
            </div>
            <p v-if="perTargetError" class="input-error-text mt-1">{{ perTargetError }}</p>
            <p v-else class="input-hint mt-1">{{ t('iqTest.admin.config.retentionPerTargetHint') }}</p>
          </div>
        </div>
        <div class="space-y-1 rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-900/40 dark:text-gray-300">
          <p v-if="baseline?.cleanup.last_cleanup_at">
            {{ t('iqTest.admin.config.lastCleanup', { time: formatIqTestTime(baseline.cleanup.last_cleanup_at, locale), count: baseline.cleanup.last_cleanup_deleted }) }}
          </p>
          <p v-else>{{ t('iqTest.admin.config.cleanupNever') }}</p>
          <p v-if="form.cleanup.enabled && baseline?.cleanup.next_cleanup_at">
            {{ t('iqTest.admin.config.nextCleanup', { time: formatIqTestTime(baseline.cleanup.next_cleanup_at, locale) }) }}
          </p>
          <p v-else-if="!form.cleanup.enabled">{{ t('iqTest.admin.config.cleanupDisabled') }}</p>
          <p v-if="baseline?.cleanup.last_cleanup_error" class="text-red-600 dark:text-red-400">{{ baseline.cleanup.last_cleanup_error }}</p>
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.config.cleanupProtected') }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="dirty || cleanupBusy" @click="previewCleanup">
            {{ t('iqTest.admin.config.previewCleanup') }}
          </button>
          <button type="button" class="btn btn-danger btn-sm" :disabled="dirty || cleanupBusy" @click="askCleanupNow">
            {{ t('iqTest.admin.config.cleanupNow') }}
          </button>
          <span v-if="dirty" class="text-xs text-amber-600 dark:text-amber-400">{{ t('iqTest.admin.config.saveHintUnsaved') }}</span>
        </div>
        <p v-if="previewResult" class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('iqTest.admin.config.cleanupPreviewResult', { total: previewResult.total, byAge: previewResult.by_age, failed: previewResult.failed_by_age, byCount: previewResult.by_count, protected: previewResult.protected_pinned }) }}
        </p>
      </section>
    </form>

    <div class="sticky bottom-4 z-10 rounded-xl border border-gray-200 bg-white/95 p-3 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-800/95">
      <div class="flex items-center justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="!dirty || saving" @click="resetFromBaseline">{{ t('iqTest.admin.prompt.undo') }}</button>
        <button type="button" class="btn btn-primary" :disabled="!dirty || saving || !valid" @click="save">
          {{ saving ? t('iqTest.admin.common.saving') : t('iqTest.admin.config.save') }}
        </button>
      </div>
    </div>

    <ConfirmDialog
      :show="showCleanupConfirm"
      :title="t('iqTest.admin.config.cleanupConfirmTitle')"
      :message="t('iqTest.admin.config.cleanupConfirmMessage', { count: cleanupPreview?.total ?? 0 })"
      :confirm-text="t('iqTest.admin.config.cleanupNow')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      :danger="true"
      @confirm="confirmCleanupNow"
      @cancel="showCleanupConfirm = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { iqTestAdminAPI, type IqTestCleanupPreview, type IqTestConfig, type IqTestConfigInput } from '@/api/admin/iqTest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import { formatIqTestTime } from '@/utils/iqTestFormat'

const emit = defineEmits<{ (e: 'cleaned'): void }>()
const { t, locale } = useI18n()
const appStore = useAppStore()

const baseline = ref<IqTestConfig | null>(null)
const loading = ref(false)
const saving = ref(false)
const cleanupBusy = ref(false)
const previewResult = ref<IqTestCleanupPreview | null>(null)
const cleanupPreview = ref<IqTestCleanupPreview | null>(null)
const showCleanupConfirm = ref(false)

const form = reactive({
  feature_enabled: false,
  visibility: 'admin' as 'all' | 'admin',
  scheduler_enabled: false,
  max_concurrency: 2,
  run_timeout_seconds: 600,
  max_retries: 3,
  max_output_tokens: 32768,
  public_history_limit: 24,
  base_url_override: '',
  cleanup: {
    enabled: true,
    interval_hours: 24,
    retention_days: 30,
    failed_retention_days: 7,
    retention_per_target: 50,
  },
})

const visibilityOptions = computed(() => [
  { value: 'admin', label: t('iqTest.admin.config.visibilityAdmin') },
  { value: 'all', label: t('iqTest.admin.config.visibilityAll') },
])

const maxRetriesError = computed(() => {
  const value = form.max_retries
  if (!Number.isInteger(value) || value < 0 || value > 10) return t('iqTest.admin.config.validationRetries')
  return ''
})
const failedRetentionError = computed(() => {
  if (form.cleanup.failed_retention_days > form.cleanup.retention_days) return t('iqTest.admin.config.validationFailedRetention')
  if (form.cleanup.failed_retention_days < 1 || form.cleanup.failed_retention_days > 3650) return t('iqTest.admin.config.validationFailedRetention')
  return ''
})
const perTargetError = computed(() => {
  const value = form.cleanup.retention_per_target
  if (value === 0) return ''
  if (value < 10 || value > 1000) return t('iqTest.admin.config.validationRetentionPerTarget')
  return ''
})
const valid = computed(() => !maxRetriesError.value && !failedRetentionError.value && !perTargetError.value)

const dirty = computed(() => {
  if (!baseline.value) return false
  const b = baseline.value
  return form.feature_enabled !== b.feature_enabled ||
    form.visibility !== b.visibility ||
    form.scheduler_enabled !== b.scheduler_enabled ||
    form.max_concurrency !== b.max_concurrency ||
    form.run_timeout_seconds !== b.run_timeout_seconds ||
    form.max_retries !== b.max_retries ||
    form.max_output_tokens !== b.max_output_tokens ||
    form.public_history_limit !== b.public_history_limit ||
    form.base_url_override.trim() !== (b.base_url_override || '') ||
    form.cleanup.enabled !== b.cleanup.enabled ||
    form.cleanup.interval_hours !== b.cleanup.interval_hours ||
    form.cleanup.retention_days !== b.cleanup.retention_days ||
    form.cleanup.failed_retention_days !== b.cleanup.failed_retention_days ||
    form.cleanup.retention_per_target !== b.cleanup.retention_per_target
})

function applyConfig(data: IqTestConfig) {
  baseline.value = data
  form.feature_enabled = data.feature_enabled
  form.visibility = data.visibility
  form.scheduler_enabled = data.scheduler_enabled
  form.max_concurrency = data.max_concurrency
  form.run_timeout_seconds = data.run_timeout_seconds
  form.max_retries = data.max_retries
  form.max_output_tokens = data.max_output_tokens
  form.public_history_limit = data.public_history_limit
  form.base_url_override = data.base_url_override || ''
  form.cleanup.enabled = data.cleanup.enabled
  form.cleanup.interval_hours = data.cleanup.interval_hours
  form.cleanup.retention_days = data.cleanup.retention_days
  form.cleanup.failed_retention_days = data.cleanup.failed_retention_days
  form.cleanup.retention_per_target = data.cleanup.retention_per_target
  previewResult.value = null
}

function resetFromBaseline() {
  if (baseline.value) applyConfig(baseline.value)
}

function sourceLabel(source: string): string {
  if (source === 'env') return 'PELICAN_TEST_BASE_URL'
  if (source === 'commit') return source
  return source
}

async function load() {
  loading.value = true
  try {
    applyConfig(await iqTestAdminAPI.getConfig())
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!baseline.value || !valid.value) return
  saving.value = true
  const payload: IqTestConfigInput = {
    feature_enabled: form.feature_enabled,
    visibility: form.visibility,
    scheduler_enabled: form.scheduler_enabled,
    max_concurrency: form.max_concurrency,
    run_timeout_seconds: form.run_timeout_seconds,
    max_retries: form.max_retries,
    max_output_tokens: form.max_output_tokens,
    public_history_limit: form.public_history_limit,
    base_url_override: form.base_url_override.trim(),
    cleanup: { ...form.cleanup },
    version: baseline.value.version,
  }
  try {
    const data = await iqTestAdminAPI.updateConfig(payload)
    applyConfig(data)
    appStore.showSuccess(t('iqTest.admin.config.saved'))
    await appStore.fetchPublicSettings(true)
  } catch (error) {
    if (extractApiErrorCode(error) === 'IQ_TEST_VERSION_CONFLICT') {
      appStore.showWarning(t('iqTest.admin.config.versionConflict'))
      await load()
    } else {
      appStore.showError(extractApiErrorMessage(error, t('iqTest.admin.config.saveFailed')))
    }
  } finally {
    saving.value = false
  }
}

async function previewCleanup() {
  cleanupBusy.value = true
  try {
    previewResult.value = await iqTestAdminAPI.cleanupPreview()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    cleanupBusy.value = false
  }
}

async function askCleanupNow() {
  cleanupBusy.value = true
  try {
    cleanupPreview.value = await iqTestAdminAPI.cleanupPreview()
    showCleanupConfirm.value = true
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    cleanupBusy.value = false
  }
}

async function confirmCleanupNow() {
  showCleanupConfirm.value = false
  cleanupBusy.value = true
  try {
    const result = await iqTestAdminAPI.cleanupNow()
    appStore.showSuccess(t('iqTest.admin.config.cleanupDone', { count: result.deleted }))
    emit('cleaned')
    await load()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('iqTest.admin.config.cleanupFailed')))
  } finally {
    cleanupBusy.value = false
  }
}

watch(() => baseline.value?.updated_at, () => { previewResult.value = null })
onMounted(load)
</script>
