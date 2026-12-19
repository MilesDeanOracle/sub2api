<template>
  <BaseDialog :show="show" :title="isEdit ? t('iqTest.admin.targets.edit') : t('iqTest.admin.targets.create')" width="wide" @close="emit('close')">
    <form id="iq-test-target-form" class="space-y-5" @submit.prevent="submit">
      <section class="space-y-4">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.targets.form.sectionGroup') }}</h3>
        <div>
          <label class="input-label mb-1.5 block" for="iq-target-group">{{ t('iqTest.admin.targets.form.group') }}</label>
          <Select
            id="iq-target-group"
            :model-value="form.group_id || ''"
            :options="groupOptions"
            :placeholder="t('iqTest.admin.targets.form.groupPlaceholder')"
            :disabled="isEdit"
            searchable
            :aria-label="t('iqTest.admin.targets.form.group')"
            @update:model-value="onGroupChange"
          />
          <p v-if="isEdit" class="input-hint mt-1">{{ t('iqTest.admin.targets.form.groupImmutable') }}</p>
        </div>
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="input-label mb-1.5 block" for="iq-target-display-name">{{ t('iqTest.admin.targets.form.displayName') }}</label>
            <input id="iq-target-display-name" v-model="form.display_name" class="input" maxlength="100" :placeholder="t('iqTest.admin.targets.form.displayNamePlaceholder')">
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-target-sort">{{ t('iqTest.admin.targets.form.sortOrder') }}</label>
            <input id="iq-target-sort" v-model.number="form.sort_order" type="number" class="input">
          </div>
        </div>
        <div class="flex flex-wrap gap-6">
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <Toggle v-model="form.is_public" />
            {{ t('iqTest.admin.targets.form.isPublic') }}
          </label>
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <Toggle v-model="form.enabled" />
            {{ t('iqTest.admin.targets.form.enabled') }}
          </label>
        </div>
      </section>

      <section class="space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.targets.form.sectionCall') }}</h3>
        <div>
          <label class="input-label mb-1.5 block" for="iq-target-key">{{ t('iqTest.admin.targets.form.apiKey') }}</label>
          <Select
            id="iq-target-key"
            :model-value="form.api_key_id || ''"
            :options="keyOptions"
            :placeholder="t('iqTest.admin.targets.form.apiKeyPlaceholder')"
            :disabled="!form.group_id || keysLoading"
            :loading="keysLoading"
            searchable
            :aria-label="t('iqTest.admin.targets.form.apiKey')"
            @update:model-value="onKeyChange"
          />
          <p v-if="form.group_id && !keysLoading && keyOptions.length === 0" class="input-hint mt-1 text-amber-600 dark:text-amber-400">
            {{ t('iqTest.admin.targets.form.apiKeyEmpty') }}
          </p>
        </div>
        <div>
          <label class="input-label mb-1.5 block">{{ t('iqTest.admin.targets.form.protocol') }}</label>
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <button
              v-for="option in protocolOptions"
              :key="option.value"
              type="button"
              class="rounded-lg border px-3 py-2 text-sm font-medium transition-colors"
              :class="form.protocol === option.value
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/20 dark:text-primary-300'
                : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-dark-600 dark:text-gray-300'"
              @click="form.protocol = option.value"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
        <div>
          <div class="mb-1.5 flex items-center justify-between gap-2">
            <label class="input-label">{{ t('iqTest.admin.targets.form.modelPool') }}</label>
            <button type="button" class="inline-flex items-center gap-1 text-xs text-primary-600 hover:underline disabled:opacity-50 dark:text-primary-400" :disabled="!form.api_key_id || modelsLoading" @click="loadModels">
              <Icon name="refresh" size="xs" :class="{ 'animate-spin': modelsLoading }" />
              {{ t('iqTest.admin.targets.form.refreshModels') }}
            </button>
          </div>
          <div class="space-y-2">
            <div v-for="(item, index) in form.model_pool" :key="index" class="flex flex-col gap-2 sm:flex-row">
              <div class="min-w-0 flex-1">
                <Select
                  :model-value="item.model"
                  :options="modelOptionsFor(item.model)"
                  :placeholder="t('iqTest.admin.targets.form.modelPlaceholder')"
                  :loading="modelsLoading"
                  searchable
                  creatable
                  :aria-label="t('iqTest.admin.targets.form.modelPool')"
                  @update:model-value="value => setModel(index, value)"
                />
              </div>
              <div class="w-full sm:w-40">
                <Select
                  :model-value="item.reasoning_effort"
                  :options="effortOptions"
                  :aria-label="t('iqTest.admin.targets.form.effortDefault')"
                  @update:model-value="value => setEffort(index, value)"
                />
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm flex-shrink-0"
                :disabled="form.model_pool.length <= 1"
                :aria-label="t('iqTest.admin.targets.form.removeModel')"
                @click="removeModel(index)"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </div>
          <button type="button" class="btn btn-secondary btn-sm mt-2" :disabled="form.model_pool.length >= 8" @click="addModel">
            <Icon name="plus" size="sm" />
            {{ t('iqTest.admin.targets.form.addModel') }}
          </button>
        </div>
        <div>
          <label class="input-label mb-1.5 block">{{ t('iqTest.admin.targets.form.rotation') }}</label>
          <Select
            :model-value="form.rotation"
            :options="rotationOptions"
            :disabled="form.model_pool.length <= 1"
            :aria-label="t('iqTest.admin.targets.form.rotation')"
            @update:model-value="value => form.rotation = String(value || 'round_robin')"
          />
        </div>
      </section>

      <section class="space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.targets.form.sectionSchedule') }}</h3>
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="input-label mb-1.5 block">{{ t('iqTest.admin.targets.form.interval') }}</label>
            <div class="flex gap-2">
              <input v-model.number="form.interval_value" type="number" min="1" class="input w-24">
              <div class="w-32">
                <Select
                  :model-value="form.interval_unit"
                  :options="unitOptions"
                  :aria-label="t('iqTest.admin.targets.form.interval')"
                  @update:model-value="value => form.interval_unit = value === 'hours' ? 'hours' : 'minutes'"
                />
              </div>
            </div>
          </div>
          <div>
            <label class="input-label mb-1.5 block" for="iq-target-jitter">{{ t('iqTest.admin.targets.form.jitter') }}</label>
            <input id="iq-target-jitter" v-model.number="form.jitter_minutes" type="number" min="0" max="60" class="input">
            <p class="input-hint mt-1">{{ t('iqTest.admin.targets.form.jitterHint') }}</p>
          </div>
        </div>
        <div>
          <div class="flex items-center gap-3">
            <Toggle v-model="form.active_hours_enabled" />
            <span class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('iqTest.admin.targets.form.activeHours') }}</span>
          </div>
          <div v-if="form.active_hours_enabled" class="mt-2 grid gap-3 sm:grid-cols-2">
            <Select
              :model-value="form.active_start_hour"
              :options="startHourOptions"
              :aria-label="t('iqTest.admin.targets.form.startHour')"
              @update:model-value="value => form.active_start_hour = Number(value ?? 0)"
            />
            <Select
              :model-value="form.active_end_hour"
              :options="endHourOptions"
              :aria-label="t('iqTest.admin.targets.form.endHour')"
              @update:model-value="value => form.active_end_hour = Number(value ?? 24)"
            />
          </div>
          <p class="input-hint mt-1">{{ t('iqTest.admin.targets.form.activeHoursHint') }}</p>
        </div>
        <div>
          <label class="input-label mb-1.5 block" for="iq-target-traffic">{{ t('iqTest.admin.targets.form.trafficGate') }}</label>
          <input id="iq-target-traffic" v-model.number="form.traffic_gate_minutes" type="number" min="0" max="1440" class="input">
          <p class="input-hint mt-1">{{ t('iqTest.admin.targets.form.trafficGateHint') }}</p>
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.targets.form.costHint') }}</p>
      </section>
      <p v-if="formError" class="text-sm text-red-600 dark:text-red-400">{{ formError }}</p>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('iqTest.admin.common.cancel') }}</button>
        <button type="submit" form="iq-test-target-form" class="btn btn-primary" :disabled="saving">
          {{ saving ? t('iqTest.admin.common.saving') : t('iqTest.admin.targets.form.submit') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminAPI } from '@/api/admin'
import { iqTestAdminAPI, type IqTestModelPoolItem, type IqTestTarget, type IqTestTargetInput } from '@/api/admin/iqTest'
import type { AdminGroup, ApiKey } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  show: boolean
  target: IqTestTarget | null
  targets: IqTestTarget[]
}>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved'): void
}>()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const currentUserId = computed(() => authStore.user?.id ?? 0)

const isEdit = computed(() => props.target !== null)
const saving = ref(false)
const formError = ref('')
const groups = ref<AdminGroup[]>([])
const apiKeys = ref<ApiKey[]>([])
const keysLoading = ref(false)
const models = ref<string[]>([])
const modelsLoading = ref(false)

const form = reactive({
  group_id: 0,
  display_name: '',
  sort_order: 0,
  enabled: true,
  is_public: true,
  api_key_id: 0,
  protocol: 'chat_completions',
  model_pool: [{ model: '', reasoning_effort: 'low' }] as IqTestModelPoolItem[],
  rotation: 'round_robin',
  interval_value: 60,
  interval_unit: 'minutes' as 'minutes' | 'hours',
  jitter_minutes: 0,
  active_hours_enabled: false,
  active_start_hour: 0,
  active_end_hour: 24,
  traffic_gate_minutes: 0,
  version: 0,
})

const protocolOptions = computed(() => [
  { value: 'chat_completions', label: t('iqTest.admin.targets.form.protocolChat') },
  { value: 'responses', label: t('iqTest.admin.targets.form.protocolResponses') },
  { value: 'anthropic_messages', label: t('iqTest.admin.targets.form.protocolMessages') },
])
const rotationOptions = computed(() => [
  { value: 'round_robin', label: t('iqTest.admin.targets.form.rotationRoundRobin') },
  { value: 'random', label: t('iqTest.admin.targets.form.rotationRandom') },
])
const unitOptions = computed(() => [
  { value: 'minutes', label: t('iqTest.admin.common.minutes') },
  { value: 'hours', label: t('iqTest.admin.common.hours') },
])
const effortOptions = computed(() => [
  { value: '', label: t('iqTest.admin.targets.form.effortDefault') },
  ...['none', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max'].map(level => ({ value: level, label: level })),
])
const startHourOptions = computed(() => Array.from({ length: 24 }, (_, i) => ({ value: i, label: String(i) })))
const endHourOptions = computed(() => Array.from({ length: 24 }, (_, i) => ({ value: i + 1, label: String(i + 1) })))

const occupiedGroupIds = computed(() => new Set(props.targets.filter(item => item.id !== props.target?.id).map(item => item.group.id)))
const groupOptions = computed(() => groups.value.map(group => ({
  value: group.id,
  label: `${group.name} · ${group.platform}${occupiedGroupIds.value.has(group.id) ? ` (${t('iqTest.admin.targets.form.groupConfigured')})` : ''}`,
  disabled: occupiedGroupIds.value.has(group.id) && group.id !== props.target?.group.id,
})))

function maskKey(value: string): string {
  if (!value) return '—'
  if (value.length <= 9) return '…'
  return `${value.slice(0, 5)}…${value.slice(-4)}`
}

const keyOptions = computed(() => apiKeys.value
  .filter(key => key.status === 'active' && key.user_id === currentUserId.value)
  .map(key => {
    const user = (key as unknown as { user?: { email?: string; username?: string } }).user
    const owner = user?.email || user?.username || `#${key.user_id}`
    return { value: key.id, label: `${key.name} · ${maskKey(key.key || '')} · ${owner}` }
  }))

function modelOptionsFor(current: string) {
  const options = models.value.map(id => ({ value: id, label: id }))
  if (current && !models.value.includes(current)) options.unshift({ value: current, label: current })
  return options
}

function setModel(index: number, value: string | number | boolean | null) {
  if (form.model_pool[index]) form.model_pool[index].model = value == null ? '' : String(value)
}
function setEffort(index: number, value: string | number | boolean | null) {
  if (form.model_pool[index]) form.model_pool[index].reasoning_effort = value == null ? '' : String(value)
}
function addModel() {
  if (form.model_pool.length < 8) form.model_pool.push({ model: '', reasoning_effort: 'low' })
}
function removeModel(index: number) {
  if (form.model_pool.length > 1) form.model_pool.splice(index, 1)
}

async function loadGroups() {
  try {
    groups.value = await adminAPI.groups.getAllIncludingInactive()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

async function loadKeys(groupId: number) {
  apiKeys.value = []
  if (!groupId) return
  keysLoading.value = true
  try {
    const page = await adminAPI.groups.getGroupApiKeys(groupId, 1, 200)
    apiKeys.value = (page.items || []) as ApiKey[]
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    keysLoading.value = false
  }
}

async function loadModels() {
  if (!form.api_key_id) return
  modelsLoading.value = true
  try {
    const list = await iqTestAdminAPI.models(form.api_key_id)
    models.value = list.map(item => item.id)
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    modelsLoading.value = false
  }
}

function onGroupChange(value: string | number | boolean | null) {
  const id = Number(value || 0)
  form.group_id = id
  form.api_key_id = 0
  const group = groups.value.find(item => item.id === id)
  if (!isEdit.value && group) {
    form.protocol = group.platform === 'anthropic' || group.platform === 'antigravity' ? 'anthropic_messages' : 'chat_completions'
  }
  void loadKeys(id)
}

function onKeyChange(value: string | number | boolean | null) {
  form.api_key_id = Number(value || 0)
  models.value = []
  void loadModels()
}

function resetForm() {
  formError.value = ''
  models.value = []
  const target = props.target
  if (target) {
    form.group_id = target.group.id
    form.display_name = target.display_name
    form.sort_order = target.sort_order
    form.enabled = target.enabled
    form.is_public = target.is_public
    form.api_key_id = target.api_key.id
    form.protocol = target.protocol
    form.model_pool = target.model_pool.length ? target.model_pool.map(item => ({ ...item })) : [{ model: '', reasoning_effort: 'low' }]
    form.rotation = target.rotation
    if (target.interval_minutes >= 60 && target.interval_minutes % 60 === 0) {
      form.interval_value = target.interval_minutes / 60
      form.interval_unit = 'hours'
    } else {
      form.interval_value = target.interval_minutes
      form.interval_unit = 'minutes'
    }
    form.jitter_minutes = target.jitter_seconds / 60
    form.active_hours_enabled = target.active_start_hour !== null && target.active_end_hour !== null
    form.active_start_hour = target.active_start_hour ?? 0
    form.active_end_hour = target.active_end_hour ?? 24
    form.traffic_gate_minutes = target.traffic_gate_minutes
    form.version = target.version
    void loadKeys(target.group.id)
    void loadModels()
  } else {
    const maxSort = props.targets.reduce((max, item) => Math.max(max, item.sort_order), 0)
    form.group_id = 0
    form.display_name = ''
    form.sort_order = maxSort + 10
    form.enabled = true
    form.is_public = true
    form.api_key_id = 0
    form.protocol = 'chat_completions'
    form.model_pool = [{ model: '', reasoning_effort: 'low' }]
    form.rotation = 'round_robin'
    form.interval_value = 60
    form.interval_unit = 'minutes'
    form.jitter_minutes = 0
    form.active_hours_enabled = false
    form.active_start_hour = 0
    form.active_end_hour = 24
    form.traffic_gate_minutes = 0
    form.version = 0
  }
}

watch(() => props.show, show => {
  if (show) {
    resetForm()
    void loadGroups()
  }
}, { immediate: true })

async function submit() {
  formError.value = ''
  if (!form.group_id) { formError.value = t('iqTest.admin.targets.form.invalid'); return }
  if (!form.api_key_id) { formError.value = t('iqTest.admin.targets.form.invalid'); return }
  const pool = form.model_pool
    .map(item => ({ model: item.model.trim(), reasoning_effort: item.reasoning_effort }))
    .filter(item => item.model !== '')
  if (pool.length === 0) { formError.value = t('iqTest.admin.targets.form.modelRequired'); return }
  const seen = new Set<string>()
  for (const item of pool) {
    if (seen.has(item.model)) { formError.value = t('iqTest.admin.targets.form.modelDuplicate'); return }
    seen.add(item.model)
  }
  const intervalMinutes = form.interval_unit === 'hours' ? form.interval_value * 60 : form.interval_value
  if (intervalMinutes < 10 || intervalMinutes > 10080) { formError.value = t('iqTest.admin.targets.form.invalid'); return }
  if (form.jitter_minutes < 0 || form.jitter_minutes > 60) { formError.value = t('iqTest.admin.targets.form.invalid'); return }
  if (form.traffic_gate_minutes < 0 || form.traffic_gate_minutes > 1440) { formError.value = t('iqTest.admin.targets.form.invalid'); return }
  if (form.active_hours_enabled && form.active_start_hour === form.active_end_hour) {
    formError.value = t('iqTest.admin.targets.form.invalid')
    return
  }
  const payload: IqTestTargetInput = {
    group_id: form.group_id,
    display_name: form.display_name.trim(),
    sort_order: form.sort_order,
    enabled: form.enabled,
    is_public: form.is_public,
    api_key_id: form.api_key_id,
    protocol: form.protocol,
    model_pool: pool,
    rotation: form.rotation,
    interval_minutes: Math.round(intervalMinutes),
    jitter_seconds: Math.round(form.jitter_minutes * 60),
    active_start_hour: form.active_hours_enabled ? form.active_start_hour : null,
    active_end_hour: form.active_hours_enabled ? form.active_end_hour : null,
    traffic_gate_minutes: form.traffic_gate_minutes,
    version: form.version,
  }
  saving.value = true
  try {
    if (props.target) await iqTestAdminAPI.updateTarget(props.target.id, payload)
    else await iqTestAdminAPI.createTarget(payload)
    emit('saved')
    emit('close')
  } catch (error) {
    if (extractApiErrorCode(error) === 'IQ_TEST_VERSION_CONFLICT') {
      appStore.showWarning(t('iqTest.admin.targets.form.versionConflict'))
      emit('saved')
      emit('close')
    } else {
      appStore.showError(extractApiErrorMessage(error, t('iqTest.admin.targets.form.invalid')))
    }
  } finally {
    saving.value = false
  }
}
</script>
