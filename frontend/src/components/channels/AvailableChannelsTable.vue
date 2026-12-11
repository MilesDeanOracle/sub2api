<template>
  <div class="table-wrapper">
    <!-- .table-wrapper 是 TablePageLayout 滚动链的挂载点：外层 .table-scroll-container
         负责卡片外观并 overflow-hidden，本层接收 overflow-y-auto 才能在内容超高时滚动。
         表格模式是一个分组一行（分组 | 平台 | 支持模型）；窄屏放不下三列，lg 以下落到
         下面的卡片列表，所以桌面表格必须保持 display: table 的 important 修饰
         （TablePageLayout 对 table 有更具体的 display 规则）。 -->
    <table
      v-if="viewMode === 'table'"
      data-testid="desktop-channels"
      class="!hidden w-full table-fixed border-collapse text-sm lg:!table"
    >
      <thead>
        <tr class="border-b border-gray-100 bg-gray-50/50 text-xs font-medium uppercase tracking-wide text-gray-500 dark:border-dark-700 dark:bg-dark-800/50 dark:text-gray-400">
          <th class="w-[280px] px-4 py-3 text-left">{{ columns.group }}</th>
          <th class="w-[212px] px-4 py-3 text-left">{{ columns.platform }}</th>
          <th class="px-4 py-3 text-left">{{ columns.supportedModels }}</th>
        </tr>
      </thead>
      <tbody v-if="loading">
        <tr>
          <td colspan="3" class="py-10 text-center">
            <Icon name="refresh" size="lg" class="inline-block animate-spin text-gray-400" />
          </td>
        </tr>
      </tbody>
      <tbody v-else-if="rows.length === 0">
        <tr>
          <td colspan="3" class="py-12 text-center">
            <slot name="empty" />
          </td>
        </tr>
      </tbody>
      <tbody v-else>
        <tr
          v-for="row in rows"
          :key="row.group.id"
          class="transition-colors hover:bg-gray-50/40 dark:hover:bg-dark-800/40"
        >
          <!-- 分组：专属/公开标签、倍率、高峰倍率，渠道名作为次要信息放在下方 -->
          <td class="px-4 py-3 align-top">
            <AvailableChannelGroupHeading
              :group="row.group"
              :user-rate-multiplier="userGroupRates[row.group.id] ?? null"
              :channel-name="row.channel?.name"
            />
          </td>

          <td class="px-4 py-3 align-top">
            <div class="flex flex-wrap gap-1.5">
              <span
                v-for="platform in availableRowPlatforms(row)"
                :key="`${row.group.id}-${platform}`"
                :class="[
                  'inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-medium uppercase',
                  platformBadgeClass(platform)
                ]"
              >
                <PlatformIcon :platform="platform as GroupPlatform" size="xs" />
                {{ platform }}
              </span>
            </div>
          </td>

          <!-- 支持模型：鼠标悬停显示该模型在本分组内的定价 -->
          <td class="px-4 py-3 align-top">
            <AvailableChannelModelList
              :models="row.supported_models"
              :pricing-key-prefix="pricingKeyPrefix"
              :no-pricing-label="noPricingLabel"
              :no-models-label="noModelsLabel"
              :show-platform="row.group.platform === 'composite'"
              :price-unit="row.group.price_unit"
            />
          </td>
        </tr>
      </tbody>
    </table>

    <!-- 分组卡片。表格模式下是窄屏（< lg）的单列列表，lg 及以上由 lg:hidden 隐藏、
         只显示上面的表格；卡片模式下是多列网格，任意宽度都显示。 -->
    <div
      :data-testid="viewMode === 'card' ? 'card-channels' : 'mobile-channels'"
      :class="
        viewMode === 'card'
          ? 'grid grid-cols-1 gap-4 p-4 md:grid-cols-2 2xl:grid-cols-3'
          : 'flex w-full min-w-0 flex-col gap-3 lg:hidden'
      "
    >
      <div v-if="loading" data-testid="group-cards-loading" class="col-span-full py-10 text-center">
        <Icon name="refresh" size="lg" class="inline-block animate-spin text-gray-400" />
      </div>
      <div v-else-if="rows.length === 0" data-testid="group-cards-empty" class="col-span-full py-12">
        <slot name="empty" />
      </div>
      <AvailableChannelGroupCard
        v-for="row in rows"
        :key="row.group.id"
        :row="row"
        :models-label="columns.supportedModels"
        :pricing-key-prefix="pricingKeyPrefix"
        :no-pricing-label="noPricingLabel"
        :no-models-label="noModelsLabel"
        :user-group-rates="userGroupRates"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import AvailableChannelGroupCard from './AvailableChannelGroupCard.vue'
import AvailableChannelGroupHeading from './AvailableChannelGroupHeading.vue'
import AvailableChannelModelList from './AvailableChannelModelList.vue'
import { availableRowPlatforms, type AvailableChannelsViewMode } from './availableChannelsFilter'
import type { UserAvailableGroupEntry } from '@/api/channels'
import type { GroupPlatform } from '@/types'
import { platformBadgeClass } from '@/utils/platformColors'

withDefaults(
  defineProps<{
    columns: {
      group: string
      platform: string
      supportedModels: string
    }
    rows: UserAvailableGroupEntry[]
    loading: boolean
    /** table：桌面表格 + 窄屏单列卡片；card：任意宽度下都是多列卡片网格。 */
    viewMode: AvailableChannelsViewMode
    pricingKeyPrefix: string
    noPricingLabel: string
    noModelsLabel: string
    /** 用户专属倍率（group_id → multiplier）；无专属时由 GroupBadge 仅显示默认倍率。 */
    userGroupRates: Record<number, number>
  }>(),
  { viewMode: 'table' }
)
</script>
