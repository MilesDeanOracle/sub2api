<template>
  <div>
    <label class="input-label">{{ t('admin.channelMonitor.form.primaryModel') }} <span class="text-red-500">*</span></label>
    <el-select
      v-model="primary"
      size="large"
      :aria-label="t('admin.channelMonitor.form.primaryModel')"
      filterable
      :loading="loading"
      :disabled="!models.length"
      :placeholder="t('resourcePool.monitor.selectModel')"
      data-testid="pool-primary-model"
    >
      <el-option v-for="model in models" :key="model" :label="model" :value="model" />
    </el-select>
    <p v-if="!loading && !models.length" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
      {{ failed ? t('resourcePool.monitor.modelsFailed') : t('resourcePool.monitor.modelsEmpty') }}
      <button type="button" class="ml-1 underline" @click="loadModels">{{ t('resourcePool.monitor.retry') }}</button>
    </p>
  </div>
  <div>
    <label class="input-label">{{ t('admin.channelMonitor.form.extraModels') }}</label>
    <el-select
      v-model="extras"
      size="large"
      :aria-label="t('admin.channelMonitor.form.extraModels')"
      filterable
      multiple
      clearable
      :disabled="!extraOptions.length"
      :placeholder="t('resourcePool.monitor.selectExtras')"
      data-testid="pool-extra-models"
    >
      <el-option v-for="model in extraOptions" :key="model" :label="model" :value="model" />
    </el-select>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { Provider } from '@/api/admin/channelMonitor'
import type { AdminGroup } from '@/types'

const props = defineProps<{ group: Pick<AdminGroup, 'id' | 'platform'>; provider: Provider }>()
const primary = defineModel<string>('primary', { required: true })
const extras = defineModel<string[]>('extras', { required: true })
const { t } = useI18n()
const models = ref<string[]>([])
const loading = ref(false)
const failed = ref(false)
const extraOptions = computed(() => models.value.filter(model => model !== primary.value))
let request = 0

async function loadModels() {
  const seq = ++request
  models.value = []
  primary.value = ''
  extras.value = []
  loading.value = true
  failed.value = false
  try {
    const platform = props.group.platform === 'composite' ? props.provider : props.group.platform
    const result = await adminAPI.channels.syncGroupModels(platform, [props.group.id])
    if (seq !== request) return
    failed.value = !result
    models.value = [...new Set(result?.models ?? [])]
  } catch {
    if (seq === request) failed.value = true
  } finally {
    if (seq === request) loading.value = false
  }
}

watch(() => [props.group.id, props.provider], loadModels, { immediate: true })
watch(primary, model => {
  if (extras.value.includes(model)) extras.value = extras.value.filter(value => value !== model)
})
</script>

<style scoped>
:deep(.el-select__wrapper) {
  border-radius: 0.75rem;
}
</style>
