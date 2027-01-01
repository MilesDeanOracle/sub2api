<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import {
  getFundReminder, previewFundReminder, saveFundReminder, testFundReminder,
  type FundEmailPreview, type FundGroup, type FundReminder
} from '@/api/admin/operations'

const props = defineProps<{ groups: FundGroup[] }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const label = (key: string) => t('operations.reminder.' + key)
const config = ref<FundReminder>()
const defaults = ref<FundReminder>()
const addresses = ref('')
const testAddress = ref('')
const loading = ref(false)
const busy = ref('')
const error = ref('')
const preview = ref<FundEmailPreview>()
const previewPanel = ref<HTMLElement>()
const subjectInput = ref<HTMLInputElement>()
const bodyInput = ref<HTMLTextAreaElement>()
const focusSubject = ref(false)
const tokens = ['time', 'mode', 'count', 'threshold', 'summary', 'results']
const tokenText = (key: string) => '{{' + key + '}}'
const units = [{ key: 'minutes', value: 1 }, { key: 'hours', value: 60 }, { key: 'days', value: 1440 }]
function duration(minutes: number) {
  const unit = minutes % 1440 === 0 ? 1440 : minutes % 60 === 0 ? 60 : 1
  return { value: minutes / unit, unit }
}
const interval = ref(duration(30))
const cooldown = ref(duration(360))
const available = computed(() => props.groups.filter(g => g.representative_id > 0))
const unavailable = computed(() => config.value?.base_urls.filter(url => !available.value.some(g => g.base_url === url)) ?? [])
watch(config, () => { preview.value = undefined }, { deep: true })

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await getFundReminder()
    config.value = data.config
    defaults.value = data.defaults
    addresses.value = data.config.recipients.join(', ')
    interval.value = duration(data.config.interval_minutes)
    cooldown.value = duration(data.config.cooldown_minutes)
  } catch (err) {
    error.value = extractApiErrorMessage(err, label('loadError'))
  } finally {
    loading.value = false
  }
}

function resetTemplate() {
  if (!config.value || !defaults.value) return
  config.value.subject = defaults.value.subject
  config.value.body = defaults.value.body
}

async function insertToken(key: string) {
  const target = focusSubject.value && key !== 'results' ? subjectInput.value : bodyInput.value
  if (!target) return
  const existing = target.value.indexOf(tokenText(key))
  if (key === 'results' && existing !== -1) {
    target.focus()
    target.setSelectionRange(existing, existing + tokenText(key).length)
    return
  }
  target.setRangeText(tokenText(key), target.selectionStart ?? 0, target.selectionEnd ?? 0, 'end')
  target.dispatchEvent(new Event('input'))
  await nextTick()
  target.focus()
}

async function submit(action: 'preview' | 'test' | 'save') {
  if (!config.value || !defaults.value || busy.value) return
  error.value = ''
  const fixed = config.value.mode === 'fixed'
  const validThreshold = Number.isFinite(config.value.threshold) && config.value.threshold >= 0
  const form: FundReminder = {
    ...config.value,
    base_urls: config.value.all_groups ? [] : config.value.base_urls,
    recipients: action === 'save' ? addresses.value.split(/[,，;；\s]+/).filter(Boolean) : [],
    interval_minutes: interval.value.value * interval.value.unit,
    cooldown_minutes: fixed ? config.value.cooldown_minutes : cooldown.value.value * cooldown.value.unit,
    threshold: fixed && !validThreshold ? defaults.value.threshold : config.value.threshold
  }
  const durations = fixed ? [interval.value] : [interval.value, cooldown.value]
  if (durations.some(d => !Number.isInteger(d.value) || d.value < 1 || d.value * d.unit > 525600)) {
    error.value = label('invalidPeriod')
  } else if (!fixed && !validThreshold) {
    error.value = label('invalidThreshold')
  } else if (action !== 'preview' && (form.enabled || action === 'test') && !form.all_groups && (!form.base_urls.length || unavailable.value.length)) {
    error.value = label('selectGroups')
  } else if (action === 'test' && !testAddress.value.trim()) {
    error.value = label('needTest')
  } else if (action === 'save' && form.enabled && !form.recipients.length) {
    error.value = label('needRecipients')
  }
  if (error.value) return
  busy.value = action
  try {
    if (action === 'preview') {
      preview.value = await previewFundReminder(form)
      await nextTick()
      previewPanel.value?.scrollIntoView?.({ block: 'nearest' })
    } else if (action === 'test') {
      await testFundReminder(form, testAddress.value.trim())
      app.showSuccess(label('sent'))
    } else {
      await saveFundReminder(form)
      app.showSuccess(label('saved'))
      emit('close')
    }
  } catch (err) {
    error.value = extractApiErrorMessage(err, label('actionError'))
  } finally {
    busy.value = ''
  }
}
onMounted(load)
</script>

<template>
  <BaseDialog :show="true" :title="label('title')" width="wide" :show-close-button="!busy" :close-on-escape="!busy" @close="!busy && emit('close')">
    <div v-if="loading" class="flex justify-center py-12"><LoadingSpinner /></div>
    <fieldset v-else-if="config" :disabled="!!busy" class="min-w-0 space-y-5 text-sm text-slate-700 dark:text-slate-200">
      <div class="flex items-center justify-between gap-3 rounded-xl bg-slate-50 p-4 dark:bg-dark-800">
        <div>
          <div class="font-semibold">{{ label('enable') }}</div>
          <p class="input-hint">{{ label('timing') }}</p>
        </div>
        <Toggle v-model="config.enabled" :aria-label="label('enable')" />
      </div>
      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label for="fund-interval" class="input-label">{{ label('interval') }}</label>
          <div class="flex gap-2">
            <input id="fund-interval" v-model.number="interval.value" type="number" min="1" step="1" class="input min-w-0" />
            <select v-model="interval.unit" class="input w-28 shrink-0" :aria-label="label('interval')">
              <option v-for="u in units" :key="u.key" :value="u.value">{{ label(u.key) }}</option>
            </select>
          </div>
        </div>
        <div>
          <div class="input-label">{{ label('mode') }}</div>
          <div class="flex gap-1 rounded-xl bg-slate-100 p-1 dark:bg-dark-800">
            <button v-for="mode in (['fixed', 'threshold'] as const)" :key="mode" type="button"
              class="flex-1 rounded-lg px-3 py-2 font-medium" :aria-pressed="config.mode === mode"
              :class="config.mode === mode && 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'"
              @click="config.mode = mode">{{ label(mode) }}</button>
          </div>
          <p class="input-hint">{{ label(config.mode === 'fixed' ? 'fixedHint' : 'thresholdHint') }}</p>
        </div>
        <template v-if="config.mode === 'threshold'">
          <div>
            <label for="fund-limit" class="input-label">{{ label('limit') }}</label>
            <input id="fund-limit" v-model.number="config.threshold" type="number" min="0" step="any" class="input" />
            <p class="input-hint">{{ label('limitHint') }}</p>
          </div>
          <div>
            <label for="fund-cooldown" class="input-label">{{ label('cooldown') }}</label>
            <div class="flex gap-2">
              <input id="fund-cooldown" v-model.number="cooldown.value" type="number" min="1" step="1" class="input min-w-0" />
              <select v-model="cooldown.unit" class="input w-28 shrink-0" :aria-label="label('cooldown')">
                <option v-for="u in units" :key="u.key" :value="u.value">{{ label(u.key) }}</option>
              </select>
            </div>
          </div>
        </template>
      </div>
      <div>
        <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
          <span class="font-medium">{{ label('scope') }}</span>
          <label v-for="all in [true, false]" :key="String(all)" class="flex cursor-pointer items-center gap-2">
            <input v-model="config.all_groups" type="radio" name="fund-scope" :value="all" class="accent-primary-600" />
            {{ label(all ? 'all' : 'custom') }}
          </label>
        </div>
        <p v-if="!available.length" class="input-hint text-amber-600">{{ label('noGroups') }}</p>
        <p v-if="config.all_groups" class="input-hint">{{ label('follow') }}</p>
        <div v-else class="mt-3 grid max-h-44 gap-1 overflow-y-auto rounded-xl border border-slate-200 p-2 dark:border-dark-700 sm:grid-cols-2">
          <label v-for="g in available" :key="g.base_url" class="flex cursor-pointer items-center gap-2 rounded-lg p-2 hover:bg-slate-50 dark:hover:bg-dark-800">
            <input v-model="config.base_urls" type="checkbox" :value="g.base_url" class="accent-primary-600" />
            <span class="min-w-0 break-all">
              {{ g.alias || g.base_url }} · {{ g.accounts.find(a => a.id === g.representative_id)?.name }}
              <span v-if="g.alias" class="block text-xs text-slate-500">{{ g.base_url }}</span>
            </span>
          </label>
          <label v-for="url in unavailable" :key="url" class="flex items-center gap-2 break-all p-2 text-amber-600">
            <input v-model="config.base_urls" type="checkbox" :value="url" />{{ url }} · {{ label('unavailable') }}
          </label>
        </div>
      </div>
      <div class="grid gap-4 border-t border-slate-100 pt-4 dark:border-dark-700 sm:grid-cols-3">
        <label>
          <span class="input-label">{{ label('channel') }}</span>
          <select v-model="config.channel" class="input"><option value="email">{{ label('email') }}</option></select>
        </label>
        <label class="sm:col-span-2">
          <span class="input-label">{{ label('recipients') }}</span>
          <textarea v-model="addresses" rows="2" class="input" :placeholder="label('addressHint')" />
        </label>
      </div>
      <div class="space-y-3">
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="mr-auto font-semibold">{{ label('template') }}</h4>
          <button type="button" class="btn btn-ghost btn-sm" @click="resetTemplate">{{ label('restore') }}</button>
          <button type="button" class="btn btn-secondary btn-sm" @click="submit('preview')">{{ label('preview') }}</button>
        </div>
        <input ref="subjectInput" v-model="config.subject" class="input" :aria-label="label('subject')" :placeholder="label('subject')" maxlength="200" @focus="focusSubject = true" />
        <textarea ref="bodyInput" v-model="config.body" rows="4" class="input font-mono" :aria-label="label('body')" :placeholder="label('body')" maxlength="10000" @focus="focusSubject = false" />
        <p class="input-hint">{{ label('tokens') }}</p>
        <div class="flex flex-wrap gap-1.5">
          <button v-for="key in tokens" :key="key" type="button" class="rounded-md bg-primary-50 px-2 py-1 text-xs text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
            @click="insertToken(key)">{{ label(key) }} {{ tokenText(key) }}</button>
        </div>
        <div v-if="preview" ref="previewPanel" class="rounded-xl border border-slate-200 p-3 dark:border-dark-700">
          <p class="text-xs text-slate-500">{{ label('example') }}</p>
          <p class="my-2 break-all font-medium">{{ preview.subject }}</p>
          <iframe :srcdoc="preview.html" sandbox="" :title="label('example')" class="h-64 w-full rounded-lg bg-white" />
        </div>
      </div>
      <div class="border-t border-slate-100 pt-4 dark:border-dark-700">
        <label for="fund-test" class="input-label">{{ label('testAddress') }}</label>
        <div class="flex flex-wrap gap-2">
          <input id="fund-test" v-model="testAddress" class="input min-w-0 flex-1 basis-52" type="email" placeholder="name@example.com" />
          <button type="button" class="btn btn-secondary" @click="submit('test')">{{ label(busy === 'test' ? 'testing' : 'test') }}</button>
        </div>
        <p class="input-hint">{{ label('testHint') }}</p>
      </div>
    </fieldset>
    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-end gap-2">
        <span v-if="error" role="alert" class="mr-auto text-sm text-red-600 dark:text-red-400">{{ error }}</span>
        <button type="button" class="btn btn-secondary" :disabled="!!busy" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button v-if="config" type="button" class="btn btn-primary" :disabled="!!busy" @click="submit('save')">{{ t('common.save') }}</button>
        <button v-else type="button" class="btn btn-primary" :disabled="loading" @click="load">{{ t('common.refresh') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>
