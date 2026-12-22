<template>
  <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
    <section class="card space-y-5 p-5">
      <div class="rounded-xl border border-gray-200 bg-gray-50/70 p-3 dark:border-dark-700 dark:bg-dark-900/40">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-xs font-semibold text-gray-700 dark:text-gray-200">
            {{ t('iqTest.admin.prompt.variables') }}
          </p>
          <span class="text-[11px] text-gray-500 dark:text-dark-400">
            {{ t('iqTest.admin.prompt.variablesHint') }}
          </span>
        </div>
        <div class="mt-2 flex flex-wrap gap-1.5">
          <button
            v-for="variable in promptVariables"
            :key="variable.token"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-2 py-1 text-xs transition-colors hover:border-primary-400 hover:bg-primary-50 dark:border-dark-600 dark:bg-dark-800 dark:hover:border-primary-500 dark:hover:bg-primary-900/20"
            @mousedown="keepInputFocus"
            @click="insertVariable(variable.token)"
          >
            <code class="font-mono text-[11px] font-semibold text-primary-700 dark:text-primary-300">{{ variable.token }}</code>
            <span class="text-gray-500 dark:text-dark-400">{{ t(variable.labelKey) }}</span>
          </button>
        </div>
        <p class="mt-2 text-[11px] leading-5 text-gray-500 dark:text-dark-400">
          {{ t('iqTest.admin.prompt.variablesNote', { random: '${random}', range: '${random:min-max}', option: '${random:a|b|c}' }) }}
        </p>
      </div>

      <div>
        <label class="input-label mb-1.5 block" for="iq-prompt-fixed">{{ t('iqTest.admin.prompt.fixedPrompt') }}</label>
        <textarea
          id="iq-prompt-fixed"
          ref="promptInputRef"
          v-model="formPrompt"
          rows="8"
          class="input w-full resize-y leading-relaxed"
          :class="{ 'input-error': promptError }"
          @focus="activeField = { kind: 'prompt' }"
        ></textarea>
        <div class="mt-1 flex items-center justify-between gap-2 text-xs">
          <span class="text-red-600 dark:text-red-400">{{ promptError }}</span>
          <span class="tabular-nums text-gray-400">{{ t('iqTest.admin.prompt.charCount', { count: formPrompt.length }) }}</span>
        </div>
        <p class="input-hint mt-1">{{ t('iqTest.admin.prompt.fixedPromptHint') }}</p>
      </div>

      <div>
        <p class="input-label mb-2">{{ t('iqTest.admin.prompt.mode') }}</p>
        <div class="grid gap-3 sm:grid-cols-2">
          <button
            type="button"
            class="rounded-xl border p-3 text-left transition-colors"
            :class="formMode === 'fixed' ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-gray-200 dark:border-dark-600'"
            @click="formMode = 'fixed'"
          >
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('iqTest.admin.prompt.modeFixed') }}</p>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.modeFixedDesc') }}</p>
          </button>
          <button
            type="button"
            class="rounded-xl border p-3 text-left transition-colors"
            :class="formMode === 'variants' ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-gray-200 dark:border-dark-600'"
            @click="formMode = 'variants'"
          >
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('iqTest.admin.prompt.modeVariants') }}</p>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.modeVariantsDesc') }}</p>
          </button>
        </div>
      </div>

      <div v-if="formMode === 'variants'">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <label class="input-label">{{ t('iqTest.admin.prompt.variants') }}</label>
          <button type="button" class="btn btn-secondary btn-sm" @click="openBatchPaste">{{ t('iqTest.admin.prompt.batchPaste') }}</button>
        </div>
        <div class="space-y-2">
          <div v-for="(_, index) in formVariants" :key="index" class="space-y-1">
            <textarea
              v-model="formVariants[index]"
              :ref="el => setVariantInputRef(index, el)"
              rows="3"
              class="input w-full resize-y text-sm"
              :placeholder="t('iqTest.admin.prompt.variantPlaceholder')"
              @focus="activeField = { kind: 'variant', index }"
            ></textarea>
            <div class="flex items-center justify-between text-xs">
              <span class="text-red-600 dark:text-red-400">{{ variantRowError(index) }}</span>
              <span class="tabular-nums text-gray-400">{{ formVariants[index].length }} / 2000</span>
              <button type="button" class="text-red-600 hover:underline dark:text-red-400" @click="removeVariant(index)">
                {{ t('iqTest.admin.prompt.removeVariant') }}
              </button>
            </div>
          </div>
        </div>
        <p v-if="variantsError" class="mt-1 text-xs text-red-600 dark:text-red-400">{{ variantsError }}</p>
        <button type="button" class="btn btn-secondary btn-sm mt-2" :disabled="formVariants.length >= 20" @click="addVariant">
          <Icon name="plus" size="sm" />
          {{ t('iqTest.admin.prompt.addVariant') }}
        </button>
        <p class="input-hint mt-2">{{ t('iqTest.admin.prompt.variantsHint') }}</p>
      </div>

      <div class="flex flex-wrap items-center gap-2 border-t border-gray-100 pt-4 dark:border-dark-700">
        <button type="button" class="btn btn-secondary" :disabled="loading || saving" @click="restoreDefault">
          {{ t('iqTest.admin.prompt.restoreDefault') }}
        </button>
        <button type="button" class="btn btn-secondary" :disabled="!dirty || saving" @click="undo">
          {{ t('iqTest.admin.prompt.undo') }}
        </button>
        <button type="button" class="btn btn-primary ml-auto" :disabled="!dirty || saving" @click="save">
          {{ saving ? t('iqTest.admin.common.saving') : t('iqTest.admin.prompt.save') }}
        </button>
      </div>
    </section>

    <aside class="space-y-4">
      <section class="card space-y-1.5 p-4 text-xs text-gray-600 dark:text-gray-300">
        <div class="flex items-center justify-between">
          <span class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.version') }}</span>
          <span class="font-semibold text-gray-900 dark:text-white">{{ baseline ? t('iqTest.admin.prompt.versionValue', { version: baseline.prompt_version }) : '—' }}</span>
        </div>
        <div v-if="baseline" class="flex items-center justify-between gap-2">
          <span class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.updatedAt') }}</span>
          <span class="tabular-nums">{{ formatIqTestTime(baseline.prompt_updated_at, locale) }}</span>
        </div>
        <div v-if="baseline" class="flex items-center justify-between gap-2">
          <span class="text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.updatedBy') }}</span>
          <span class="truncate">{{ baseline.prompt_updated_by_email || (baseline.prompt_updated_by ? `#${baseline.prompt_updated_by}` : '—') }}</span>
        </div>
      </section>

      <section>
        <h3 class="mb-2 text-sm font-semibold text-gray-900 dark:text-white">{{ t('iqTest.admin.prompt.preview') }}</h3>
        <IqTestPromptCard />
      </section>

      <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.saveNote') }}</p>
    </aside>

    <BaseDialog :show="showBatchPaste" :title="t('iqTest.admin.prompt.batchPasteTitle')" width="wide" @close="showBatchPaste = false">
      <p class="mb-2 text-xs text-gray-500 dark:text-dark-400">{{ t('iqTest.admin.prompt.batchPasteHint') }}</p>
      <textarea v-model="batchText" rows="10" class="input w-full resize-y text-sm"></textarea>
      <template #footer>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" @click="showBatchPaste = false">{{ t('iqTest.admin.common.cancel') }}</button>
          <button type="button" class="btn btn-primary" @click="applyBatchPaste">{{ t('iqTest.admin.common.confirm') }}</button>
        </div>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :show="showTriggerConfirm"
      :title="t('iqTest.admin.prompt.confirmTriggerTitle')"
      :message="t('iqTest.admin.prompt.confirmTriggerMessage')"
      :confirm-text="t('iqTest.admin.common.confirm')"
      :cancel-text="t('iqTest.admin.common.cancel')"
      @confirm="triggerAll"
      @cancel="showTriggerConfirm = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave } from 'vue-router'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import IqTestPromptCard from '@/components/iqTest/IqTestPromptCard.vue'
import { iqTestAdminAPI, type IqTestPrompt } from '@/api/admin/iqTest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import { formatIqTestTime } from '@/utils/iqTestFormat'

const emit = defineEmits<{ (e: 'dirty-change', dirty: boolean): void }>()
const { t, locale } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const saving = ref(false)
const baseline = ref<IqTestPrompt | null>(null)
const formPrompt = ref('')
const formMode = ref('fixed')
const formVariants = ref<string[]>([])
const promptError = ref('')
const variantsError = ref('')
const showBatchPaste = ref(false)
const batchText = ref('')
const showTriggerConfirm = ref(false)

type PromptField = { kind: 'prompt' } | { kind: 'variant'; index: number }
const activeField = ref<PromptField>({ kind: 'prompt' })
const promptInputRef = ref<HTMLTextAreaElement | null>(null)
const variantInputRefs = ref<Record<number, HTMLTextAreaElement>>({})

const promptVariables = [
  { token: '${systime}', labelKey: 'iqTest.admin.prompt.variableLabels.systime' },
  { token: '${date}', labelKey: 'iqTest.admin.prompt.variableLabels.date' },
  { token: '${time}', labelKey: 'iqTest.admin.prompt.variableLabels.time' },
  { token: '${weekday}', labelKey: 'iqTest.admin.prompt.variableLabels.weekday' },
  { token: '${season}', labelKey: 'iqTest.admin.prompt.variableLabels.season' },
  { token: '${random}', labelKey: 'iqTest.admin.prompt.variableLabels.random' },
  { token: '${random:1-10}', labelKey: 'iqTest.admin.prompt.variableLabels.randomRange' },
  { token: '${random:A|B|C}', labelKey: 'iqTest.admin.prompt.variableLabels.randomOption' },
  { token: '${uuid}', labelKey: 'iqTest.admin.prompt.variableLabels.uuid' },
] as const

function setVariantInputRef(index: number, el: unknown) {
  if (el instanceof HTMLTextAreaElement) variantInputRefs.value[index] = el
  else delete variantInputRefs.value[index]
}

function keepInputFocus(event: MouseEvent) {
  event.preventDefault()
}

function spliceVariable(el: HTMLTextAreaElement | null | undefined, current: string, token: string) {
  const focused = el != null && document.activeElement === el
  const start = focused ? el.selectionStart : current.length
  const end = focused ? el.selectionEnd : current.length
  return {
    next: current.slice(0, start) + token + current.slice(end),
    cursor: start + token.length,
  }
}

async function insertVariable(token: string) {
  if (activeField.value.kind === 'variant' && formMode.value === 'variants') {
    const index = activeField.value.index
    if (index >= 0 && index < formVariants.value.length) {
      const el = variantInputRefs.value[index]
      const { next, cursor } = spliceVariable(el, formVariants.value[index] ?? '', token)
      formVariants.value[index] = next
      await nextTick()
      el?.focus()
      el?.setSelectionRange(cursor, cursor)
      return
    }
  }
  const el = promptInputRef.value
  const { next, cursor } = spliceVariable(el, formPrompt.value, token)
  formPrompt.value = next
  await nextTick()
  el?.focus()
  el?.setSelectionRange(cursor, cursor)
}

const normalizedVariants = computed(() => formVariants.value.map(item => item.trim()).filter(Boolean))
const dirty = computed(() => {
  if (!baseline.value) return false
  if (formPrompt.value !== baseline.value.prompt) return true
  if (formMode.value !== baseline.value.prompt_mode) return true
  const a = normalizedVariants.value
  const b = baseline.value.prompt_variants || []
  return a.length !== b.length || a.some((value, index) => value !== b[index])
})

function emitDirty() {
  emit('dirty-change', dirty.value)
}
watch(dirty, emitDirty)

watch(formMode, mode => {
  if (mode !== 'variants') activeField.value = { kind: 'prompt' }
})

function variantRowError(index: number): string {
  const value = formVariants.value[index]?.trim() || ''
  if (value.length > 2000) return t('iqTest.admin.prompt.variantTooLong')
  return ''
}

function applyPrompt(data: IqTestPrompt, keepEdits: boolean) {
  baseline.value = data
  if (!keepEdits) {
    formPrompt.value = data.prompt
    formMode.value = data.prompt_mode
    formVariants.value = [...(data.prompt_variants || [])]
    promptError.value = ''
    variantsError.value = ''
  }
}

async function load(keepEdits = false) {
  loading.value = true
  try {
    const data = await iqTestAdminAPI.getPrompt()
    applyPrompt(data, keepEdits)
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  } finally {
    loading.value = false
  }
}

function addVariant() {
  if (formVariants.value.length < 20) formVariants.value.push('')
}
function removeVariant(index: number) {
  formVariants.value.splice(index, 1)
  if (activeField.value.kind === 'variant') activeField.value = { kind: 'prompt' }
}
function openBatchPaste() {
  batchText.value = ''
  showBatchPaste.value = true
}
function applyBatchPaste() {
  const lines = batchText.value.split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  for (const line of lines) {
    if (formVariants.value.length >= 20) break
    if (!formVariants.value.map(v => v.trim()).includes(line)) formVariants.value.push(line)
  }
  showBatchPaste.value = false
}

async function restoreDefault() {
  try {
    formPrompt.value = await iqTestAdminAPI.defaultPrompt()
    appStore.showInfo(t('iqTest.admin.prompt.restoreConfirm'))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

function undo() {
  if (!baseline.value) return
  formPrompt.value = baseline.value.prompt
  formMode.value = baseline.value.prompt_mode
  formVariants.value = [...(baseline.value.prompt_variants || [])]
  promptError.value = ''
  variantsError.value = ''
}

function validate(): boolean {
  promptError.value = ''
  variantsError.value = ''
  const prompt = formPrompt.value.trim()
  if (!prompt) promptError.value = t('iqTest.admin.prompt.promptRequired')
  else if (prompt.length > 4000) promptError.value = t('iqTest.admin.prompt.promptTooLong')
  if (formMode.value === 'variants') {
    const variants = normalizedVariants.value
    if (variants.length === 0) variantsError.value = t('iqTest.admin.prompt.variantsRequired')
    else if (variants.length > 20) variantsError.value = t('iqTest.admin.prompt.tooManyVariants')
    else if (variants.some(item => item.length > 2000)) variantsError.value = t('iqTest.admin.prompt.variantTooLong')
  }
  return !promptError.value && !variantsError.value
}

async function save() {
  if (!baseline.value || !validate()) return
  saving.value = true
  try {
    const data = await iqTestAdminAPI.updatePrompt({
      prompt: formPrompt.value.trim(),
      prompt_mode: formMode.value,
      prompt_variants: normalizedVariants.value,
      version: baseline.value.version,
    })
    applyPrompt(data, false)
    appStore.showSuccess(t('iqTest.admin.prompt.saved', { version: data.prompt_version }))
    showTriggerConfirm.value = true
  } catch (error) {
    if (extractApiErrorCode(error) === 'IQ_TEST_VERSION_CONFLICT') {
      appStore.showWarning(t('iqTest.admin.prompt.versionConflict'))
      await load(true)
    } else {
      appStore.showError(extractApiErrorMessage(error, t('iqTest.admin.prompt.saveFailed')))
    }
  } finally {
    saving.value = false
  }
}

async function triggerAll() {
  showTriggerConfirm.value = false
  try {
    const result = await iqTestAdminAPI.triggerAll()
    appStore.showSuccess(t('iqTest.admin.prompt.triggerQueued', { queued: result.queued, skipped: result.skipped }))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error))
  }
}

onBeforeRouteLeave(() => {
  if (!dirty.value) return true
  return window.confirm(t('iqTest.admin.prompt.unsavedMessage'))
})

onMounted(() => { void load() })
defineExpose({ isDirty: () => dirty.value })
</script>
