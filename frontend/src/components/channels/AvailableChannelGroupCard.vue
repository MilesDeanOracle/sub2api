<template>
  <article
    class="flex min-w-0 flex-col gap-3 rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-800"
    data-testid="available-channel-group-card"
  >
    <AvailableChannelGroupHeading
      :group="row.group"
      :user-rate-multiplier="userGroupRates[row.group.id] ?? null"
      :channel-name="row.channel?.name"
    />

    <div class="flex flex-wrap gap-1.5">
      <span
        v-for="platform in platforms"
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

    <div class="min-w-0">
      <p class="mb-1.5 text-[11px] font-medium uppercase tracking-wide text-gray-500 dark:text-gray-400">
        {{ modelsLabel }}
        <span class="ml-1 normal-case tracking-normal text-gray-400">({{ row.supported_models.length }})</span>
      </p>
      <!-- composite 分组一行里混有多个平台的模型，在模型标签上标出各自平台。 -->
      <AvailableChannelModelList
        :models="row.supported_models"
        :pricing-key-prefix="pricingKeyPrefix"
        :no-pricing-label="noPricingLabel"
        :no-models-label="noModelsLabel"
        :show-platform="row.group.platform === 'composite'"
        :price-unit="row.group.price_unit"
      />
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import AvailableChannelGroupHeading from './AvailableChannelGroupHeading.vue'
import AvailableChannelModelList from './AvailableChannelModelList.vue'
import { availableRowPlatforms } from './availableChannelsFilter'
import type { UserAvailableGroupEntry } from '@/api/channels'
import type { GroupPlatform } from '@/types'
import { platformBadgeClass } from '@/utils/platformColors'

const props = defineProps<{
  row: UserAvailableGroupEntry
  modelsLabel: string
  pricingKeyPrefix?: string
  noPricingLabel?: string
  noModelsLabel?: string
  /** 用户专属倍率（group_id → multiplier）；无专属时由 GroupBadge 仅显示默认倍率。 */
  userGroupRates: Record<number, number>
}>()

const platforms = computed(() => availableRowPlatforms(props.row))
</script>
