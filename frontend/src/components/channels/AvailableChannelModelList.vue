<template>
  <div class="flex min-w-0 flex-wrap gap-1">
    <!-- 鼠标悬停 / 聚焦模型时由 SupportedModelChip 弹出该模型在本分组内的定价。
         超长的模型名在卡片里截断（完整名称见弹层标题），避免撑破容器。 -->
    <SupportedModelChip
      v-for="model in models"
      :key="`${model.platform}-${model.name}`"
      class="max-w-full [&>span]:max-w-full"
      :model="model"
      :pricing-key-prefix="pricingKeyPrefix"
      :no-pricing-label="noPricingLabel"
      :show-platform="showPlatform"
      :price-unit="priceUnit"
    />
    <span v-if="models.length === 0" class="text-xs text-gray-400">{{ noModelsLabel }}</span>
  </div>
</template>

<script setup lang="ts">
import SupportedModelChip from './SupportedModelChip.vue'
import type { UserSupportedModel } from '@/api/channels'

withDefaults(
  defineProps<{
    models: UserSupportedModel[]
    pricingKeyPrefix?: string
    noPricingLabel?: string
    noModelsLabel?: string
    /** composite 分组一行里混有多个平台的模型时，在模型标签上标出各自平台。 */
    showPlatform?: boolean
    /** 分组定价的展示单位（如 ¥）；空字符串表示默认 $。 */
    priceUnit?: string
  }>(),
  {
    pricingKeyPrefix: 'availableChannels.pricing',
    noPricingLabel: '',
    noModelsLabel: '',
    showPlatform: false,
    priceUnit: ''
  }
)
</script>
