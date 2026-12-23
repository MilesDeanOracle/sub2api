package handler

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// AvailableChannelHandler 处理用户侧「可用渠道」查询。
//
// 页面以分组为行：每个分组展示其可调度账号提供的模型，以及每个模型在该分组内的实收
// 定价。模型来自账号「模型限制 - 白名单」的并集（与 GET /v1/models 同口径，停止调度的
// 账号不计入），而不是渠道管理里配置的模型；定价按实际扣费口径：分组模型定价 →
// 渠道定价 → 全局默认价（LiteLLM）。
//
// 返回前按用户裁剪：
//  1. 行过滤：只保留当前用户可访问的分组；
//  2. 字段白名单：仅返回用户需要的字段（省略渠道的 BillingModelSource / RestrictModels、
//     内部 ID / Status 等管理字段）。
type AvailableChannelHandler struct {
	channelService    *service.ChannelService
	gatewayService    *service.GatewayService
	modelPlazaService *service.ModelPlazaService
	apiKeyService     *service.APIKeyService
	settingService    *service.SettingService
}

// NewAvailableChannelHandler 创建用户侧可用渠道 handler。
func NewAvailableChannelHandler(
	channelService *service.ChannelService,
	gatewayService *service.GatewayService,
	modelPlazaService *service.ModelPlazaService,
	apiKeyService *service.APIKeyService,
	settingService *service.SettingService,
) *AvailableChannelHandler {
	return &AvailableChannelHandler{
		channelService:    channelService,
		gatewayService:    gatewayService,
		modelPlazaService: modelPlazaService,
		apiKeyService:     apiKeyService,
		settingService:    settingService,
	}
}

// featureEnabled 返回 available-channels 开关是否启用。默认关闭（opt-in）。
func (h *AvailableChannelHandler) featureEnabled(c *gin.Context) bool {
	if h.settingService == nil {
		return false
	}
	return h.settingService.GetAvailableChannelsRuntime(c.Request.Context()).Enabled
}

// userAvailableGroup 用户可见的分组概要（白名单字段）。
//
// 前端据此区分专属 vs 公开分组（IsExclusive）、订阅 vs 标准分组（SubscriptionType，
// 订阅视觉加深），并展示默认倍率与高峰倍率规则；用户专属倍率前端走
// /groups/rates，和 API 密钥页面保持一致。
type userAvailableGroup struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	Platform           string  `json:"platform"`
	SubscriptionType   string  `json:"subscription_type"`
	RateMultiplier     float64 `json:"rate_multiplier"`
	PriceUnit          string  `json:"price_unit"`
	PeakRateEnabled    bool    `json:"peak_rate_enabled"`
	PeakStart          string  `json:"peak_start"`
	PeakEnd            string  `json:"peak_end"`
	PeakRateMultiplier float64 `json:"peak_rate_multiplier"`
	IsExclusive        bool    `json:"is_exclusive"`
}

// userAvailableChannelRef 分组所属渠道的名称信息；分组没有关联启用中的渠道时为 nil。
// 渠道只作为次要信息展示，不再决定模型列表。
type userAvailableChannelRef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// userSupportedModelPricing 用户可见的定价字段白名单。
type userSupportedModelPricing struct {
	BillingMode                string                   `json:"billing_mode"`
	InputPrice                 *float64                 `json:"input_price"`
	OutputPrice                *float64                 `json:"output_price"`
	CacheWritePrice            *float64                 `json:"cache_write_price"`
	CacheWrite1hPrice          *float64                 `json:"cache_write_1h_price"`
	CacheWrite12hPrice         *float64                 `json:"cache_write_12h_price"`
	CacheReadPrice             *float64                 `json:"cache_read_price"`
	ReasoningEffortMultipliers map[string]float64       `json:"reasoning_effort_multipliers,omitempty"`
	ImageInputPrice            *float64                 `json:"image_input_price"`
	ImageOutputPrice           *float64                 `json:"image_output_price"`
	PerRequestPrice            *float64                 `json:"per_request_price"`
	Intervals                  []userPricingIntervalDTO `json:"intervals"`
}

// userPricingIntervalDTO 定价区间白名单（去掉内部 ID、SortOrder 等前端不渲染的字段）。
type userPricingIntervalDTO struct {
	MinTokens            int      `json:"min_tokens"`
	MaxTokens            *int     `json:"max_tokens"`
	TierLabel            string   `json:"tier_label,omitempty"`
	InputPrice           *float64 `json:"input_price"`
	OutputPrice          *float64 `json:"output_price"`
	CacheWritePrice      *float64 `json:"cache_write_price"`
	CacheWrite1hPrice    *float64 `json:"cache_write_1h_price"`
	CacheWrite12hPrice   *float64 `json:"cache_write_12h_price"`
	CacheReadPrice       *float64 `json:"cache_read_price"`
	InputMultiplier      *float64 `json:"input_multiplier"`
	OutputMultiplier     *float64 `json:"output_multiplier"`
	CacheWriteMultiplier *float64 `json:"cache_write_multiplier"`
	CacheReadMultiplier  *float64 `json:"cache_read_multiplier"`
	PerRequestPrice      *float64 `json:"per_request_price"`
}

// userSupportedModel 用户可见的支持模型条目。
type userSupportedModel struct {
	Name     string                     `json:"name"`
	Platform string                     `json:"platform"`
	Pricing  *userSupportedModelPricing `json:"pricing"`
}

// userAvailableGroupEntry 用户可见的一行：一个分组及其此刻支持的模型。
type userAvailableGroupEntry struct {
	Group           userAvailableGroup       `json:"group"`
	Channel         *userAvailableChannelRef `json:"channel"`
	SupportedModels []userSupportedModel     `json:"supported_models"`
}

// List 列出当前用户可见的「可用渠道」，一个分组一条。
// GET /api/v1/channels/available
func (h *AvailableChannelHandler) List(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	// Feature 未启用时返回空数组（不暴露渠道信息）。检查放在认证之后，
	// 保持与未开关前的 401 行为一致：未登录先 401，登录后再按开关决定。
	if !h.featureEnabled(c) {
		response.Success(c, []userAvailableGroupEntry{})
		return
	}

	groups, err := h.apiKeyService.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	acceptLanguage := c.GetHeader("Accept-Language")
	out := make([]userAvailableGroupEntry, 0, len(groups))
	for i := range groups {
		group := &groups[i]
		models := availableChannelGroupModels(c.Request.Context(), h.gatewayService, group)
		if len(models) == 0 {
			// 此刻不提供任何模型的分组没有可展示的内容。
			continue
		}
		out = append(out, h.buildGroupEntry(c.Request.Context(), group, models, acceptLanguage))
	}

	response.Success(c, out)
}

// AdminSyncGroupModels 只挂载在管理端渠道定价路由。新建或编辑渠道时分组选择
// 尚未保存，按表单中的分组查询，不受用户侧可用渠道页面开关或当前用户订阅限制。
func (h *AvailableChannelHandler) AdminSyncGroupModels(c *gin.Context) {
	var req struct {
		Platform string  `json:"platform" binding:"required"`
		GroupIDs []int64 `json:"group_ids" binding:"required,min=1,dive,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !domain.IsConcretePlatform(req.Platform) {
		response.BadRequest(c, "A valid platform and group IDs are required")
		return
	}

	ctx := c.Request.Context()
	seenGroups := make(map[int64]bool)
	seenModels := make(map[string]bool)
	models := make([]string, 0)
	for _, id := range req.GroupIDs {
		if seenGroups[id] {
			continue
		}
		seenGroups[id] = true
		group, err := h.gatewayService.ResolveGroupByID(ctx, id)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if group.Platform != req.Platform && group.Platform != service.PlatformComposite {
			response.BadRequest(c, "Group does not match the pricing platform")
			return
		}
		entries, err := loadAvailableChannelGroupModels(ctx, h.gatewayService, group)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		for _, entry := range entries {
			if entry.Platform != req.Platform && entry.Platform != service.PlatformComposite {
				continue
			}
			name := strings.TrimSpace(entry.Name)
			key := strings.ToLower(name)
			if name != "" && !seenModels[key] {
				seenModels[key] = true
				models = append(models, name)
			}
		}
	}
	response.Success(c, gin.H{"models": models})
}

// 用户侧跳过读取失败的分组，管理端同步则需将读取错误返回，避免导入不完整的列表。
func availableChannelGroupModels(ctx context.Context, gatewayService *service.GatewayService, group *service.Group) []listedGroupModel {
	models, _ := loadAvailableChannelGroupModels(ctx, gatewayService, group)
	return models
}

// loadAvailableChannelGroupModels 返回分组此刻可列出的模型。
//
// 口径与 GET /v1/models 对该分组一致：只算可调度的账号（停止调度的不算），模型取账号
// 「模型限制 - 白名单」的并集，账号都没配置时回落平台默认列表，再套用分组模型白名单。
// 区别在于每次请求都直接查库，不走 /v1/models 的列表缓存。分组在所属平台下没有可调度
// 账号时不展示，也不回落默认列表。
// Composite 分组按具体平台展开，路由公开 ID 归在 composite 平台下。
func loadAvailableChannelGroupModels(ctx context.Context, gatewayService *service.GatewayService, group *service.Group) ([]listedGroupModel, error) {
	if group == nil || gatewayService == nil {
		return nil, nil
	}
	catalog, err := gatewayService.LoadGroupModelCatalog(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	lister := catalogGroupModelsLister(gatewayService, catalog)

	if group.Platform == service.PlatformComposite {
		return compositeGroupModels(ctx, gatewayService, lister, group), nil
	}

	platform := group.Platform
	if _, hasAccounts := lister.platform(ctx, &group.ID, platform); !hasAccounts {
		return nil, nil
	}
	names := groupListableModels(ctx, gatewayService, lister, group, platform)
	if group.ModelAllowlistEnabled() {
		names = group.ModelAllowlist.FilterForListing(modelListingSource(platform, names, defaultModelIDsForPlatform(platform)))
	} else if names == nil {
		// nil 表示没有账号声明白名单（等于放行全部），与 /v1/models 一样展示平台默认列表。
		names = defaultModelIDsForPlatform(platform)
	}
	models := make([]listedGroupModel, 0, len(names))
	for _, name := range names {
		models = append(models, listedGroupModel{Name: name, Platform: platform})
	}
	return models, nil
}

// compositeGroupModels 是 composite 分组的 availableChannelGroupModels：先按具体平台
// 收集，开启模型白名单时再按白名单过滤（保持原顺序）。
func compositeGroupModels(ctx context.Context, gatewayService *service.GatewayService, lister groupModelsLister, group *service.Group) []listedGroupModel {
	groupID := &group.ID
	entries := compositeAvailableModelsWithPlatform(ctx, gatewayService, lister, groupID, "", true)
	if !group.ModelAllowlistEnabled() {
		return entries
	}
	if len(entries) == 0 {
		// 没有可调度账号和路由的分组不展示。/v1/models 此时还会拿 composite 默认
		// 列表过一遍白名单，但那是给客户端兜底的，页面上没有可展示的内容。
		return nil
	}
	source := make([]string, 0, len(entries))
	for _, entry := range entries {
		source = append(source, entry.Name)
	}
	allowed := make(map[string]struct{}, len(source))
	for _, name := range group.ModelAllowlist.FilterForListing(source) {
		allowed[name] = struct{}{}
	}
	filtered := make([]listedGroupModel, 0, len(entries))
	for _, entry := range entries {
		if _, ok := allowed[entry.Name]; ok {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// buildGroupEntry 把一个分组及其模型组装成用户可见的一条记录：分组概要、所属渠道的
// 名称，以及每个模型在该分组内的实收定价。
func (h *AvailableChannelHandler) buildGroupEntry(ctx context.Context, group *service.Group, models []listedGroupModel, acceptLanguage string) userAvailableGroupEntry {
	entry := userAvailableGroupEntry{
		Group:           userAvailableGroupFrom(group, acceptLanguage),
		SupportedModels: make([]userSupportedModel, 0, len(models)),
	}
	if channel := h.channelForGroup(ctx, group.ID); channel != nil {
		entry.Channel = &userAvailableChannelRef{Name: channel.Name, Description: channel.Description}
	}
	for _, model := range models {
		var channelPricing *service.ChannelModelPricing
		if h.channelService != nil {
			channelPricing = h.channelService.GetChannelModelPricing(ctx, group.ID, model.Name)
		}
		pricing := channelPricing
		if h.modelPlazaService != nil {
			// 非具体平台（composite 路由公开 ID）按分组自身平台解析定价。
			platform := model.Platform
			if platform == service.PlatformComposite {
				platform = ""
			}
			pricing = h.modelPlazaService.DisplayPricingFor(ctx, group, model.Name, platform, channelPricing).Pricing
		}
		entry.SupportedModels = append(entry.SupportedModels, userSupportedModel{
			Name:     model.Name,
			Platform: model.Platform,
			Pricing:  toUserPricing(pricing),
		})
	}
	return entry
}

func (h *AvailableChannelHandler) channelForGroup(ctx context.Context, groupID int64) *service.Channel {
	if h.channelService == nil {
		return nil
	}
	channel, err := h.channelService.GetChannelForGroup(ctx, groupID)
	if err != nil {
		// 渠道只是次要信息，读不到不影响模型与定价的展示。
		return nil
	}
	return channel
}

func userAvailableGroupFrom(group *service.Group, acceptLanguage string) userAvailableGroup {
	return userAvailableGroup{
		ID:                 group.ID,
		Name:               group.I18n.LocalizeName(acceptLanguage, group.Name),
		Platform:           group.Platform,
		SubscriptionType:   group.SubscriptionType,
		RateMultiplier:     group.RateMultiplier,
		PriceUnit:          group.PriceUnit,
		PeakRateEnabled:    group.PeakRateEnabled,
		PeakStart:          group.PeakStart,
		PeakEnd:            group.PeakEnd,
		PeakRateMultiplier: group.PeakRateMultiplier,
		IsExclusive:        group.IsExclusive,
	}
}

// toUserPricingIntervals 将定价区间转换为用户 DTO 白名单形态；nil 入参返回 nil（JSON omitempty 可省略）。
func toUserPricingIntervals(src []service.PricingInterval) []userPricingIntervalDTO {
	if src == nil {
		return nil
	}
	intervals := make([]userPricingIntervalDTO, 0, len(src))
	for _, iv := range src {
		intervals = append(intervals, userPricingIntervalDTO{
			MinTokens:            iv.MinTokens,
			MaxTokens:            iv.MaxTokens,
			TierLabel:            iv.TierLabel,
			InputPrice:           iv.InputPrice,
			OutputPrice:          iv.OutputPrice,
			CacheWritePrice:      iv.CacheWritePrice,
			CacheWrite1hPrice:    iv.CacheWrite1hPrice,
			CacheWrite12hPrice:   iv.CacheWrite12hPrice,
			CacheReadPrice:       iv.CacheReadPrice,
			InputMultiplier:      iv.InputMultiplier,
			OutputMultiplier:     iv.OutputMultiplier,
			CacheWriteMultiplier: iv.CacheWriteMultiplier,
			CacheReadMultiplier:  iv.CacheReadMultiplier,
			PerRequestPrice:      iv.PerRequestPrice,
		})
	}
	return intervals
}

// toUserPricing 将 service 层定价转换为用户 DTO；入参为 nil 时返回 nil。
func toUserPricing(p *service.ChannelModelPricing) *userSupportedModelPricing {
	if p == nil {
		return nil
	}
	intervals := toUserPricingIntervals(p.Intervals)
	if intervals == nil {
		// 用户侧定价的 intervals 固定输出数组（空配置为 []），保持既有契约。
		intervals = []userPricingIntervalDTO{}
	}
	billingMode := string(p.BillingMode)
	if billingMode == "" {
		billingMode = string(service.BillingModeToken)
	}
	return &userSupportedModelPricing{
		BillingMode:                billingMode,
		InputPrice:                 p.InputPrice,
		OutputPrice:                p.OutputPrice,
		CacheWritePrice:            p.CacheWritePrice,
		CacheWrite1hPrice:          p.CacheWrite1hPrice,
		CacheWrite12hPrice:         p.CacheWrite12hPrice,
		CacheReadPrice:             p.CacheReadPrice,
		ReasoningEffortMultipliers: p.ReasoningEffortMultipliers,
		ImageInputPrice:            p.ImageInputPrice,
		ImageOutputPrice:           p.ImageOutputPrice,
		PerRequestPrice:            p.PerRequestPrice,
		Intervals:                  intervals,
	}
}
