<template>
  <div ref="shellRef" class="pelican-preview" :class="{ 'pelican-preview-embedded': embedded }">
    <div v-if="showToolbar" class="pelican-preview-toolbar">
      <div v-if="!embedded" class="text-xs text-gray-500 dark:text-dark-400">
        {{ t('pelican.play') }}
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!html" @click="replay">
          {{ t('pelican.replay') }}
        </button>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!html" @click="toggleFullscreen">
          {{ t('pelican.fullscreen') }}
        </button>
        <button v-if="allowNewTab" type="button" class="btn btn-secondary btn-sm" :disabled="!html" @click="openNewTab">
          {{ t('pelican.openNewTab') }}
        </button>
      </div>
    </div>

    <div v-if="prepared" ref="stageRef" class="pelican-preview-stage" :class="{ 'pelican-preview-fitted': fitContent }" :style="stageStyle">
      <iframe
        v-if="!fitContent || stageReady"
        :key="frameKey"
        ref="frameRef"
        :srcdoc="fitContent ? undefined : prepared"
        :title="title"
        :style="frameStyle"
        :scrolling="fitContent ? 'no' : undefined"
        class="pelican-preview-frame"
        sandbox="allow-scripts"
        referrerpolicy="no-referrer"
        loading="eager"
      />
    </div>
    <div v-else class="pelican-preview-empty">
      {{ t('pelican.noHtml') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import { prepareArtifactDocument } from '@/lib/pelican/artifact'

const props = withDefaults(
  defineProps<{
    html: string | null
    title?: string
    allowNewTab?: boolean
    embedded?: boolean
    fitContent?: boolean
    aspectRatio?: string
    showToolbar?: boolean
  }>(),
  { title: 'Pelican animation', allowNewTab: true, embedded: false, fitContent: false, aspectRatio: '16 / 10', showToolbar: true }
)

const { t } = useI18n()
const stageStyle = computed<CSSProperties>(() => ({ '--pelican-aspect-ratio': props.aspectRatio } as CSSProperties))
const shellRef = ref<HTMLElement | null>(null)
const stageRef = ref<HTMLElement | null>(null)
const frameRef = ref<HTMLIFrameElement | null>(null)
const stageSize = ref({ width: 0, height: 0 })
let resizeObserver: ResizeObserver | undefined
const frameKey = ref(0)
// Read the host nonce synchronously so the very first srcdoc already carries
// it; the site CSP has no 'unsafe-inline' and srcdoc inherits that policy.
const scriptNonce = ref<string | undefined>(document.querySelector<HTMLScriptElement>('script[nonce]')?.nonce || undefined)

const prepared = computed(() =>
  props.html ? prepareArtifactDocument(props.html, scriptNonce.value) : ''
)

// A sized stage doesn't guarantee the iframe has a viewport yet. Commit the
// frame's layout before inline scripts read innerWidth/innerHeight for canvas.
watch(frameRef, frame => {
  if (!frame || !props.fitContent) return
  frame.getBoundingClientRect()
  frame.srcdoc = prepared.value
}, { flush: 'post' })

function parseAspectRatio(value: string): number {
  const parts = value.split('/').map(part => Number(part.trim()))
  if (parts.length === 2 && Number.isFinite(parts[0]) && Number.isFinite(parts[1]) && parts[0] > 0 && parts[1] > 0) {
    return parts[0] / parts[1]
  }
  const numeric = Number(value)
  return Number.isFinite(numeric) && numeric > 0 ? numeric : 16 / 10
}

const frameScale = computed(() => {
  if (!props.fitContent) return 1
  const width = 1280
  const height = Math.round(width / parseAspectRatio(props.aspectRatio))
  return Math.min(stageSize.value.width / width, stageSize.value.height / height)
})

// The fitted frame must never be laid out at scale(0): an iframe first painted
// with an empty rect loads its document as hidden (rAF suspended), leaving
// JS-driven artwork blank until the iframe element is recreated by replay.
// Require both dimensions to be positive before mounting the iframe.
const stageReady = computed(() =>
  !props.fitContent || (stageSize.value.width > 0 && stageSize.value.height > 0 && frameScale.value > 0)
)

const frameStyle = computed<CSSProperties | undefined>(() => {
  if (!props.fitContent) return undefined
  const width = 1280
  const height = Math.round(width / parseAspectRatio(props.aspectRatio))
  return { width: `${width}px`, height: `${height}px`, transform: `translate(-50%, -50%) scale(${frameScale.value})` }
})

// Recreate the iframe whenever the source document changes so switching
// history/run entries always reloads the sandboxed srcdoc cleanly.
watch(
  () => [props.html, props.fitContent, props.aspectRatio] as const,
  () => { frameKey.value += 1 }
)

function measureStage() {
  const stage = stageRef.value
  if (!stage) return
  stageSize.value = { width: stage.clientWidth, height: stage.clientHeight }
}

watch(stageRef, stage => {
  resizeObserver?.disconnect()
  if (stage) resizeObserver?.observe(stage)
  measureStage()
})

onMounted(() => {
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(measureStage)
    if (stageRef.value) resizeObserver.observe(stageRef.value)
  }
  measureStage()
})

onUnmounted(() => resizeObserver?.disconnect())

function replay(): void {
  frameKey.value += 1
}

async function toggleFullscreen(): Promise<void> {
  const shell = shellRef.value
  if (!shell) {
    return
  }
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen()
      return
    }
    await shell.requestFullscreen()
  } catch {
    openNewTab()
  }
}

function openNewTab(): void {
  // Operations artifacts must remain inside the iframe sandbox, including
  // browsers where Fullscreen API is unavailable.
  if (!props.allowNewTab || !prepared.value) {
    return
  }
  const blob = new Blob([prepared.value], { type: 'text/html;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  window.open(url, '_blank', 'noopener')
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
</script>

<style scoped>
.pelican-preview {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.pelican-preview-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

/* Wall cards need an edge-to-edge canvas; the existing standalone preview
   keeps its toolbar and frame. Controls overlay the canvas in embedded mode. */
.pelican-preview-embedded {
  position: relative;
  gap: 0;
}

.pelican-preview-embedded .pelican-preview-toolbar {
  position: absolute;
  top: 0.5rem;
  right: 0.5rem;
  z-index: 1;
  opacity: 0;
  transition: opacity 150ms;
}

.pelican-preview-embedded:hover .pelican-preview-toolbar,
.pelican-preview-embedded:focus-within .pelican-preview-toolbar {
  opacity: 1;
}

@media (hover: none) {
  .pelican-preview-embedded .pelican-preview-toolbar {
    opacity: 1;
  }
}

.pelican-preview-embedded .pelican-preview-stage {
  border: 0;
  border-radius: 0;
}

.pelican-preview-stage {
  position: relative;
  width: 100%;
  aspect-ratio: var(--pelican-aspect-ratio, 16 / 10);
  max-height: 70vh;
  overflow: hidden;
  border: 1px solid rgb(229 231 235);
  border-radius: 0.75rem;
  background: #0f172a;
}

:global(.dark) .pelican-preview-stage {
  border-color: rgb(51 65 85);
}

.pelican-preview-frame {
  display: block;
  width: 100%;
  height: 100%;
  border: 0;
  background: #ffffff;
}

.pelican-preview-fitted .pelican-preview-frame {
  position: absolute;
  top: 50%;
  left: 50%;
  max-width: none;
  transform-origin: center;
}

.pelican-preview-empty {
  display: flex;
  min-height: 12rem;
  align-items: center;
  justify-content: center;
  border: 1px dashed rgb(209 213 219);
  border-radius: 0.75rem;
  color: rgb(107 114 128);
  font-size: 0.875rem;
}

:global(.dark) .pelican-preview-empty {
  border-color: rgb(51 65 85);
  color: rgb(148 163 184);
}

.pelican-preview:fullscreen {
  padding: 1rem;
  background: #0b1220;
}

.pelican-preview:fullscreen .pelican-preview-stage {
  flex: 1;
  aspect-ratio: auto;
  max-height: none;
}

.pelican-preview:fullscreen .pelican-preview-toolbar {
  color: #e2e8f0;
}
</style>
