<template>
  <div ref="root" class="h-full w-full overflow-hidden">
    <PelicanArtifactPreview
      v-if="html"
      :html="html"
      embedded
      fit-content
      :show-toolbar="false"
      aspect-ratio="1 / 1"
      :title="run.model"
      class="h-full w-full"
    />
    <div v-else class="flex h-full w-full items-center justify-center bg-gray-100 text-gray-400 dark:bg-dark-900">
      <Icon :name="placeholderIcon" size="sm" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import PelicanArtifactPreview from '@/components/pelican/PelicanArtifactPreview.vue'
import { iqTestAdminAPI, type IqTestRun } from '@/api/admin/iqTest'
import { getCachedArtifact, storeArtifact } from '@/lib/pelican/contentCache'

const props = defineProps<{ run: IqTestRun }>()
const root = ref<HTMLElement | null>(null)
const visible = ref(false)
const html = ref<string | null>(null)
const failed = ref(false)
let observer: IntersectionObserver | undefined
let fetchSeq = 0

const placeholderIcon = computed(() => {
  if (props.run.status === 'failed' || props.run.status === 'cancelled' || failed.value) return 'x'
  return 'sparkles'
})

async function load() {
  if (props.run.status !== 'succeeded' || html.value !== null) return
  const id = props.run.id
  const cacheKey = `iq:${id}`
  const cached = getCachedArtifact(cacheKey)
  if (cached !== undefined) {
    html.value = cached
    return
  }
  const seq = ++fetchSeq
  try {
    const fetched = await iqTestAdminAPI.runContent(id)
    storeArtifact(cacheKey, fetched)
    if (seq === fetchSeq && props.run.id === id) html.value = fetched
  } catch {
    if (seq === fetchSeq) failed.value = true
  }
}

watch([visible, () => props.run.id, () => props.run.status], ([inView]) => {
  if (inView) void load()
})

watch(() => props.run.id, () => {
  fetchSeq++
  html.value = null
  failed.value = false
  if (visible.value) void load()
})

onMounted(() => {
  if (!('IntersectionObserver' in window)) {
    visible.value = true
    return
  }
  observer = new IntersectionObserver(entries => {
    visible.value = entries.some(entry => entry.isIntersecting)
  }, { rootMargin: '150px' })
  if (root.value) observer.observe(root.value)
})

onUnmounted(() => observer?.disconnect())
</script>

<style scoped>
:deep(.pelican-preview-frame) {
  pointer-events: none;
}
:deep(.pelican-preview-stage) {
  border: 0;
  border-radius: 0;
  background: #f3f4f6;
}
</style>
