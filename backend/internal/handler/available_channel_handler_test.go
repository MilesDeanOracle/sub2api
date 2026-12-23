//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUserAvailableChannel_Unauthenticated401(t *testing.T) {
	// 没有 AuthSubject 注入时，handler 应返回 401 且不触达 service 依赖。
	gin.SetMode(gin.TestMode)
	h := &AvailableChannelHandler{} // nil services — 401 路径不会调用它们
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/channels/available", nil)

	h.List(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// availableChannelRepoStub 只实现渠道缓存构建用到的两个查询。
type availableChannelRepoStub struct {
	service.ChannelRepository

	channels       []service.Channel
	groupPlatforms map[int64]string
}

func (s *availableChannelRepoStub) ListAll(context.Context) ([]service.Channel, error) {
	return s.channels, nil
}

func (s *availableChannelRepoStub) GetGroupPlatforms(_ context.Context, groupIDs []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(groupIDs))
	for _, id := range groupIDs {
		out[id] = s.groupPlatforms[id]
	}
	return out, nil
}

func availableChannelPrice(value float64) *float64 { return &value }

// availableChannelGatewayForTest 用模型列表测试同一套桩构造 GatewayService。
func availableChannelGatewayForTest(repo service.AccountRepository) *service.GatewayService {
	return newGatewayModelsHandlerForTest(repo).gatewayService
}

func whitelistedAccount(id int64, platform string, models ...string) service.Account {
	mapping := make(map[string]any, len(models))
	for _, model := range models {
		mapping[model] = model
	}
	return service.Account{ID: id, Platform: platform, Credentials: map[string]any{"model_mapping": mapping}}
}

func listedModelNames(models []listedGroupModel) []string {
	names := make([]string, 0, len(models))
	for _, model := range models {
		names = append(names, model.Name)
	}
	return names
}

func TestAdminSyncGroupModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groups := &groupMapRepo{groups: map[int64]*service.Group{
		1: {ID: 1, Platform: service.PlatformOpenAI, ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"model-a", "model-b"}}},
		2: {ID: 2, Platform: service.PlatformComposite},
		3: {ID: 3, Platform: service.PlatformAnthropic},
		4: {ID: 4, Platform: service.PlatformOpenAI},
	}}
	accounts := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		1: {whitelistedAccount(1, service.PlatformOpenAI, "model-a", "model-b", "blocked")},
		2: {whitelistedAccount(2, service.PlatformOpenAI, "MODEL-A", "model-c"), whitelistedAccount(3, service.PlatformAnthropic, "other")},
	}}
	h := &AvailableChannelHandler{gatewayService: service.NewGatewayService(
		accounts, groups, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)}
	request := func(payload string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/channels/pricing/sync-group-models", strings.NewReader(payload))
		h.AdminSyncGroupModels(c)
		return w
	}
	for _, tc := range []struct {
		ids  string
		want []string
	}{
		{"[1,2,1]", []string{"model-a", "model-b", "model-c"}},
		{"[4]", []string{}},
	} {
		w := request(`{"platform":"openai","group_ids":` + tc.ids + `}`)
		require.Equal(t, http.StatusOK, w.Code)
		var result struct {
			Data struct {
				Models []string `json:"models"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, tc.want, result.Data.Models)
	}
	for _, payload := range []string{
		`{"platform":"openai","group_ids":[]}`,
		`{"platform":"openai","group_ids":[0]}`,
		`{"platform":"unknown","group_ids":[1]}`,
		`{"platform":"openai","group_ids":[1,3]}`,
	} {
		require.Equal(t, http.StatusBadRequest, request(payload).Code, payload)
	}
	require.Equal(t, http.StatusNotFound, request(`{"platform":"openai","group_ids":[1,99]}`).Code)
}

func TestAvailableChannelGroupModels_UsesAccountWhitelists(t *testing.T) {
	// 分组的模型来自其账号的白名单并集，而不是渠道管理里配置的模型。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		7: {
			whitelistedAccount(1, service.PlatformAnthropic, "claude-a", "claude-b"),
			whitelistedAccount(2, service.PlatformAnthropic, "claude-b", "claude-c"),
		},
	}}
	group := &service.Group{ID: 7, Platform: service.PlatformAnthropic}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	require.Equal(t, []string{"claude-a", "claude-b", "claude-c"}, listedModelNames(models))
	for _, model := range models {
		require.Equal(t, service.PlatformAnthropic, model.Platform)
	}
}

func TestAvailableChannelGroupModels_ListsOnlyAccountWhitelist(t *testing.T) {
	// 账号在「模型限制 - 白名单」里配了模型，就只列白名单，不补平台默认模型。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		7: {whitelistedAccount(1, service.PlatformOpenAI, "gpt-image-2.6-sunburst", "gpt-image-2.6-flare")},
	}}
	group := &service.Group{ID: 7, Platform: service.PlatformOpenAI}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	require.Equal(t, []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"}, listedModelNames(models))
	for _, model := range models {
		require.Equal(t, service.PlatformOpenAI, model.Platform)
	}
}

func TestAvailableChannelGroupModels_FollowsAccountEdits(t *testing.T) {
	// 调整账号白名单后再请求，页面立即反映：这里不走 /v1/models 的列表缓存。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		7: {whitelistedAccount(1, service.PlatformAnthropic, "claude-a")},
	}}
	gatewayService := availableChannelGatewayForTest(repo)
	group := &service.Group{ID: 7, Platform: service.PlatformAnthropic}

	first := availableChannelGroupModels(context.Background(), gatewayService, group)
	require.Equal(t, []string{"claude-a"}, listedModelNames(first))

	repo.byGroup[7] = []service.Account{whitelistedAccount(1, service.PlatformAnthropic, "claude-b")}
	second := availableChannelGroupModels(context.Background(), gatewayService, group)
	require.Equal(t, []string{"claude-b"}, listedModelNames(second))
}

func TestAvailableChannelGroupModels_FallsBackToPlatformDefaultsWithoutWhitelist(t *testing.T) {
	// 账号启用中但没配白名单（= 不限制模型）：与 /v1/models 一致，展示平台默认列表。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		8: {{ID: 1, Platform: service.PlatformAnthropic}},
	}}
	group := &service.Group{ID: 8, Platform: service.PlatformAnthropic}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	require.Equal(t, defaultModelIDsForPlatform(service.PlatformAnthropic), listedModelNames(models))
}

func TestAvailableChannelGroupModels_HidesGroupWithoutSchedulableAccounts(t *testing.T) {
	// 分组里的账号都停止调度：不展示，也不回落平台默认列表。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{}}
	group := &service.Group{ID: 8, Platform: service.PlatformAnthropic}

	require.Nil(t, availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group))
}

func TestAvailableChannelGroupModels_HidesGroupWithoutAccountOnItsPlatform(t *testing.T) {
	// 分组平台是 anthropic，组内只有 zhipu 账号：调度器不会把请求发给它们，分组没有
	// 可展示的内容。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		11: {whitelistedAccount(1, service.PlatformZhipu, "glm-x")},
	}}
	group := &service.Group{ID: 11, Platform: service.PlatformAnthropic}

	require.Nil(t, availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group))
}

func TestAvailableChannelGroupModels_AppliesModelAllowlist(t *testing.T) {
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		9: {whitelistedAccount(1, service.PlatformAnthropic, "claude-a", "claude-b")},
	}}
	group := &service.Group{
		ID:             9,
		Platform:       service.PlatformAnthropic,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"claude-a"}},
	}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	require.Equal(t, []string{"claude-a"}, listedModelNames(models))
}

func TestAvailableChannelGroupModels_CompositeKeepsEachModelsPlatform(t *testing.T) {
	// Composite 分组按具体平台展开，每个模型带上自己所属的平台。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		10: {
			whitelistedAccount(1, service.PlatformOpenAI, "gpt-x"),
			whitelistedAccount(2, service.PlatformAnthropic, "claude-a"),
		},
	}}
	group := &service.Group{ID: 10, Platform: service.PlatformComposite}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	byName := make(map[string]string, len(models))
	for _, model := range models {
		byName[model.Name] = model.Platform
	}
	require.Equal(t, map[string]string{
		"gpt-x":    service.PlatformOpenAI,
		"claude-a": service.PlatformAnthropic,
	}, byName)
}

func TestAvailableChannelGroupModels_CompositeOnlyListsPlatformsOfItsAccounts(t *testing.T) {
	// Composite 分组只展开有账号的平台：没有账号的平台不补默认模型，CN 平台不回落
	// Claude 默认列表。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		12: {whitelistedAccount(1, service.PlatformZhipu, "glm-x")},
	}}
	group := &service.Group{ID: 12, Platform: service.PlatformComposite}

	models := availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group)

	require.Equal(t, []listedGroupModel{{Name: "glm-x", Platform: service.PlatformZhipu}}, models)
}

func TestAvailableChannelGroupModels_CompositeWithoutAccountsStaysHiddenUnderAllowlist(t *testing.T) {
	// 开了模型白名单也不会把一个没有账号的分组带回来。
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{}}
	group := &service.Group{
		ID:             13,
		Platform:       service.PlatformComposite,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-5"}},
	}

	require.Nil(t, availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(repo), group))
}

func TestAvailableChannelGroupModels_NilGroup(t *testing.T) {
	require.Nil(t, availableChannelGroupModels(context.Background(), availableChannelGatewayForTest(&gatewayModelsAccountRepoStub{}), nil))
}

func TestBuildGroupEntry_GroupsModelsAndChannel(t *testing.T) {
	// 一行 = 一个分组：分组概要、所属渠道名称，以及每个模型在该分组内的定价。
	priced := service.ChannelModelPricing{
		Platform:    service.PlatformAnthropic,
		Models:      []string{"claude-a"},
		BillingMode: service.BillingModeToken,
		InputPrice:  availableChannelPrice(3e-6),
		OutputPrice: availableChannelPrice(1.5e-5),
	}
	repo := &availableChannelRepoStub{
		channels: []service.Channel{{
			ID:           5,
			Name:         "官方直连",
			Description:  "直连渠道",
			Status:       service.StatusActive,
			GroupIDs:     []int64{7},
			ModelPricing: []service.ChannelModelPricing{priced},
		}},
		groupPlatforms: map[int64]string{7: service.PlatformAnthropic},
	}
	// 不接计费与全局定价：展示价就是渠道定价，便于断言查找结果。
	h := &AvailableChannelHandler{
		channelService:    service.NewChannelService(repo, nil, nil, nil, nil),
		modelPlazaService: service.NewModelPlazaService(nil, nil, nil, nil, nil),
	}
	group := &service.Group{
		ID:               7,
		Name:             "g-main",
		Platform:         service.PlatformAnthropic,
		SubscriptionType: "subscription",
		RateMultiplier:   0.5,
		IsExclusive:      true,
	}
	models := []listedGroupModel{
		{Name: "claude-a", Platform: service.PlatformAnthropic},
		{Name: "claude-b", Platform: service.PlatformAnthropic},
	}

	entry := h.buildGroupEntry(context.Background(), group, models, "")

	require.Equal(t, userAvailableGroup{
		ID: 7, Name: "g-main", Platform: service.PlatformAnthropic, SubscriptionType: "subscription",
		RateMultiplier: 0.5, IsExclusive: true,
	}, entry.Group)
	require.Equal(t, &userAvailableChannelRef{Name: "官方直连", Description: "直连渠道"}, entry.Channel)
	require.Len(t, entry.SupportedModels, 2)
	require.Equal(t, "claude-a", entry.SupportedModels[0].Name)
	require.Equal(t, service.PlatformAnthropic, entry.SupportedModels[0].Platform)
	require.Equal(t, availableChannelPrice(3e-6), entry.SupportedModels[0].Pricing.InputPrice)
	require.Equal(t, availableChannelPrice(1.5e-5), entry.SupportedModels[0].Pricing.OutputPrice)
	// 渠道没给 claude-b 配价，也没有全局默认价可用：定价为空而不是编一个。
	require.Nil(t, entry.SupportedModels[1].Pricing)
}

func TestBuildGroupEntry_GroupPricingWinsOverChannelPricing(t *testing.T) {
	channelPrice := service.ChannelModelPricing{
		Platform:    service.PlatformAnthropic,
		Models:      []string{"claude-a"},
		BillingMode: service.BillingModeToken,
		InputPrice:  availableChannelPrice(3e-6),
	}
	repo := &availableChannelRepoStub{
		channels: []service.Channel{{
			ID: 5, Name: "ch", Status: service.StatusActive, GroupIDs: []int64{7},
			ModelPricing: []service.ChannelModelPricing{channelPrice},
		}},
		groupPlatforms: map[int64]string{7: service.PlatformAnthropic},
	}
	h := &AvailableChannelHandler{
		channelService:    service.NewChannelService(repo, nil, nil, nil, nil),
		modelPlazaService: service.NewModelPlazaService(nil, nil, nil, nil, nil),
	}
	group := &service.Group{
		ID:       7,
		Platform: service.PlatformAnthropic,
		ModelPricing: []service.ChannelModelPricing{{
			Models:      []string{"claude-a"},
			BillingMode: service.BillingModeToken,
			InputPrice:  availableChannelPrice(9e-6),
		}},
	}

	entry := h.buildGroupEntry(context.Background(), group, []listedGroupModel{{Name: "claude-a", Platform: service.PlatformAnthropic}}, "")

	require.Equal(t, availableChannelPrice(9e-6), entry.SupportedModels[0].Pricing.InputPrice)
}

func TestBuildGroupEntry_WithoutChannelOrServices(t *testing.T) {
	h := &AvailableChannelHandler{}
	group := &service.Group{ID: 1, Name: "g", Platform: service.PlatformOpenAI, PriceUnit: "¥", PeakRateEnabled: true, PeakStart: "08:00", PeakEnd: "10:00", PeakRateMultiplier: 1.5}

	entry := h.buildGroupEntry(context.Background(), group, []listedGroupModel{{Name: "gpt-x", Platform: service.PlatformOpenAI}}, "")

	require.Nil(t, entry.Channel)
	require.Nil(t, entry.SupportedModels[0].Pricing)
	require.Equal(t, "¥", entry.Group.PriceUnit)
	require.Equal(t, "08:00", entry.Group.PeakStart)
	require.Equal(t, 1.5, entry.Group.PeakRateMultiplier)
}

func TestUserAvailableGroupEntry_FieldWhitelist(t *testing.T) {
	// 响应只暴露用户需要的字段：分组概要、渠道名称、模型与定价。
	entry := userAvailableGroupEntry{
		Group:           userAvailableGroup{ID: 7, Name: "g", Platform: "anthropic"},
		Channel:         &userAvailableChannelRef{Name: "ch", Description: "desc"},
		SupportedModels: []userSupportedModel{{Name: "claude-a", Platform: "anthropic", Pricing: toUserPricing(&service.ChannelModelPricing{BillingMode: service.BillingModeToken})}},
	}

	body, err := json.Marshal(entry)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(body, &decoded))
	require.ElementsMatch(t, []string{"group", "channel", "supported_models"}, mapKeys(decoded))
	group := decoded["group"].(map[string]any)
	require.ElementsMatch(t, []string{
		"id", "name", "platform", "subscription_type", "rate_multiplier", "price_unit",
		"peak_rate_enabled", "peak_start", "peak_end", "peak_rate_multiplier", "is_exclusive",
	}, mapKeys(group))
	channel := decoded["channel"].(map[string]any)
	require.ElementsMatch(t, []string{"name", "description"}, mapKeys(channel))
	model := decoded["supported_models"].([]any)[0].(map[string]any)
	require.ElementsMatch(t, []string{"name", "platform", "pricing"}, mapKeys(model))

	// 没有渠道时输出 null，前端据此隐藏渠道名。
	withoutChannel, err := json.Marshal(userAvailableGroupEntry{})
	require.NoError(t, err)
	require.Contains(t, string(withoutChannel), `"channel":null`)
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}
