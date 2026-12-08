<template>
  <div class="min-w-0">
    <div class="flex flex-wrap items-center gap-1.5">
      <!-- 专属分组（紫色 shield）与公开分组（灰色 globe）用标签区分，和 API 密钥页一致。 -->
      <span
        class="inline-flex items-center gap-0.5 text-[10px] font-medium uppercase"
        :class="
          group.is_exclusive
            ? 'text-purple-600 dark:text-purple-400'
            : 'text-gray-500 dark:text-gray-400'
        "
        :title="
          group.is_exclusive
            ? t('availableChannels.exclusiveTooltip')
            : t('availableChannels.publicTooltip')
        "
      >
        <Icon :name="group.is_exclusive ? 'shield' : 'globe'" size="xs" class="h-3 w-3" />
        {{ group.is_exclusive ? t('availableChannels.exclusive') : t('availableChannels.public') }}
      </span>
      <GroupBadge
        :name="group.name"
        :platform="group.platform as GroupPlatform"
        :subscription-type="(group.subscription_type || 'standard') as SubscriptionType"
        :rate-multiplier="group.rate_multiplier"
        :user-rate-multiplier="userRateMultiplier"
        :truncate="false"
        always-show-rate
      />
      <span
        v-if="hasPeakRate(group)"
        class="inline-flex items-center gap-1 rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
        :title="peakRateTitle"
        data-testid="available-channel-peak-rate"
      >
        <Icon name="clock" size="xs" class="h-3 w-3" />
        {{ peakRateLabel }}
      </span>
    </div>
    <!-- 渠道只作为次要信息：模型与定价以分组为准，渠道名放在分组下方。 -->
    <p
      v-if="channelName"
      class="mt-1.5 truncate text-xs text-gray-500 dark:text-gray-400"
      :title="t('availableChannels.viaChannel', { name: channelName })"
      data-testid="available-channel-via"
    >
      {{ t('availableChannels.viaChannel', { name: channelName }) }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { UserAvailableGroup } from '@/api/channels'
import type { GroupPlatform, SubscriptionType } from '@/types'
import { useAppStore } from '@/stores/app'
import { hasPeakRate as groupHasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'

const props = defineProps<{
  group: UserAvailableGroup
  /** 用户专属倍率；无专属倍率时传 null，GroupBadge 只显示默认倍率。 */
  userRateMultiplier: number | null
  /** 分组所属渠道名；没有关联渠道时不传，不占位。 */
  channelName?: string
}>()

const { t } = useI18n()
const appStore = useAppStore()

function hasPeakRate(group: UserAvailableGroup): boolean {
  return groupHasPeakRate(group)
}

const peakRateLabel = computed(() =>
  formatPeakRateWindow(props.group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
)

const peakRateTitle = computed(
  () => t('common.peakRateTooltip', { window: peakRateLabel.value }) + t('common.peakRateImageNote')
)
</script>
