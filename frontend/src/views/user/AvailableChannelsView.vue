<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-col justify-between gap-4 lg:flex-row lg:items-start">
          <div class="flex flex-1 flex-wrap items-center gap-3">
            <div class="w-full sm:min-w-40 sm:max-w-64 sm:flex-1">
              <Select
                v-model="groupFilter"
                :options="groupOptions"
                searchable
                clearable
                :placeholder="t('availableChannels.filters.groupPlaceholder')"
                :search-placeholder="t('availableChannels.filters.groupSearch')"
                :aria-label="t('availableChannels.filters.groupLabel')"
                data-testid="available-channels-filter-group"
              />
            </div>
            <div class="w-full sm:min-w-40 sm:max-w-64 sm:flex-1">
              <Select
                v-model="platformFilter"
                :options="platformOptions"
                clearable
                :placeholder="t('availableChannels.filters.platformPlaceholder')"
                :aria-label="t('availableChannels.filters.platformLabel')"
                data-testid="available-channels-filter-platform"
              >
                <template #option="{ option }">
                  <PlatformIcon :platform="String(option.value) as GroupPlatform" size="xs" />
                  <span class="select-option-label">{{ option.label }}</span>
                  <Icon
                    v-if="platformFilter === option.value"
                    name="check"
                    size="sm"
                    class="text-primary-500"
                    :stroke-width="2"
                  />
                </template>
              </Select>
            </div>
            <div class="w-full sm:min-w-40 sm:max-w-64 sm:flex-1">
              <Select
                v-model="modelFilter"
                :options="modelOptions"
                searchable
                clearable
                :placeholder="t('availableChannels.filters.modelPlaceholder')"
                :search-placeholder="t('availableChannels.filters.modelSearch')"
                :aria-label="t('availableChannels.filters.modelLabel')"
                data-testid="available-channels-filter-model"
              />
            </div>
            <button
              v-if="hasActiveFilters"
              type="button"
              class="btn btn-ghost"
              data-testid="available-channels-clear-filters"
              @click="clearFilters"
            >
              <Icon name="x" size="sm" />
              {{ t('availableChannels.clearFilters') }}
            </button>
          </div>

          <div class="flex w-full flex-shrink-0 flex-wrap items-center justify-end gap-3 lg:w-auto">
            <div
              class="tabs inline-flex h-10 w-auto self-center"
              role="group"
              :aria-label="t('availableChannels.viewMode.label')"
            >
              <button
                type="button"
                class="tab inline-flex items-center gap-1.5 !px-3 !py-1.5"
                :class="viewMode === 'table' ? 'tab-active' : ''"
                :aria-pressed="viewMode === 'table'"
                :title="t('availableChannels.viewMode.table')"
                data-testid="available-channels-view-table"
                @click="setViewMode('table')"
              >
                <Icon name="menu" size="sm" />
                {{ t('availableChannels.viewMode.table') }}
              </button>
              <button
                type="button"
                class="tab inline-flex items-center gap-1.5 !px-3 !py-1.5"
                :class="viewMode === 'card' ? 'tab-active' : ''"
                :aria-pressed="viewMode === 'card'"
                :title="t('availableChannels.viewMode.card')"
                data-testid="available-channels-view-card"
                @click="setViewMode('card')"
              >
                <Icon name="grid" size="sm" />
                {{ t('availableChannels.viewMode.card') }}
              </button>
            </div>
            <button
              @click="loadChannels"
              :disabled="loading"
              class="btn btn-secondary"
              :title="t('common.refresh', 'Refresh')"
            >
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <AvailableChannelsTable
          :columns="columnLabels"
          :rows="filteredRows"
          :loading="loading"
          :view-mode="viewMode"
          :user-group-rates="userGroupRates"
          pricing-key-prefix="availableChannels.pricing"
          :no-pricing-label="t('availableChannels.noPricing')"
          :no-models-label="t('availableChannels.noModels')"
        >
          <template #empty>
            <Icon name="inbox" size="xl" class="mx-auto mb-3 h-12 w-12 text-gray-400" />
            <p class="text-sm text-gray-500 dark:text-gray-400">{{ emptyLabel }}</p>
            <button
              v-if="hasActiveFilters"
              type="button"
              class="btn btn-ghost mt-3"
              data-testid="available-channels-empty-clear-filters"
              @click="clearFilters"
            >
              {{ t('availableChannels.clearFilters') }}
            </button>
          </template>
        </AvailableChannelsTable>
      </template>
    </TablePageLayout>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import AvailableChannelsTable from '@/components/channels/AvailableChannelsTable.vue'
import {
  EMPTY_FILTERS,
  availableGroupOptions,
  availableModelOptions,
  availablePlatformOptions,
  filterAvailableGroupEntries,
  hasAnyFilter,
  loadAvailableChannelsViewMode,
  retainValidFilters,
  saveAvailableChannelsViewMode,
  type AvailableChannelsViewMode
} from '@/components/channels/availableChannelsFilter'
import userChannelsAPI, { type UserAvailableGroupEntry } from '@/api/channels'
import userGroupsAPI from '@/api/groups'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import type { GroupPlatform } from '@/types'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const rows = ref<UserAvailableGroupEntry[]>([])
const userGroupRates = ref<Record<number, number>>({})
const loading = ref(false)

// ── 筛选：分组 / 平台 / 模型 ──────────────────────────────────────
const groupFilter = ref<number | null>(EMPTY_FILTERS.groupId)
const platformFilter = ref<string>(EMPTY_FILTERS.platform)
const modelFilter = ref<string>(EMPTY_FILTERS.model)

const filters = computed(() => ({
  groupId: groupFilter.value,
  platform: platformFilter.value,
  model: modelFilter.value
}))
const hasActiveFilters = computed(() => hasAnyFilter(filters.value))

/**
 * 三个下拉互为约束：每个下拉只列出在其他两维当前选择下仍有结果的选项，
 * 所以可选的组合都不会筛空。
 */
const groupOptions = computed(() => availableGroupOptions(rows.value, filters.value))
const platformOptions = computed(() =>
  availablePlatformOptions(rows.value, filters.value, CONCRETE_PLATFORM_OPTIONS)
)
const modelOptions = computed(() => availableModelOptions(rows.value, filters.value))

const filteredRows = computed(() => filterAvailableGroupEntries(rows.value, filters.value))

const emptyLabel = computed(() =>
  hasActiveFilters.value ? t('availableChannels.noMatch') : t('availableChannels.empty')
)

function clearFilters() {
  groupFilter.value = EMPTY_FILTERS.groupId
  platformFilter.value = EMPTY_FILTERS.platform
  modelFilter.value = EMPTY_FILTERS.model
}

// ── 显示方式：表格 / 卡片 ────────────────────────────────────────
const viewMode = ref<AvailableChannelsViewMode>(loadAvailableChannelsViewMode())

function setViewMode(mode: AvailableChannelsViewMode) {
  viewMode.value = mode
  saveAvailableChannelsViewMode(mode)
}

const columnLabels = computed(() => ({
  group: t('availableChannels.columns.group'),
  platform: t('availableChannels.columns.platform'),
  supportedModels: t('availableChannels.columns.supportedModels')
}))

async function loadChannels() {
  loading.value = true
  try {
    // 分组列表和用户专属倍率并发拉取。专属倍率失败不阻塞展示——
    // 失败时只是无法渲染专属倍率角标，降级为仅显示默认倍率。
    const [list, rates] = await Promise.all([
      userChannelsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates().catch((err: unknown) => {
        console.error('Failed to load user group rates:', err)
        return {} as Record<number, number>
      }),
    ])
    rows.value = list
    userGroupRates.value = rates
    // 刷新后分组/模型可能已经变化：丢掉已不存在的筛选项，避免筛选停在看不见的值上。
    const valid = retainValidFilters(list, filters.value)
    groupFilter.value = valid.groupId
    platformFilter.value = valid.platform
    modelFilter.value = valid.model
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  } finally {
    loading.value = false
  }
}

onMounted(loadChannels)
</script>
