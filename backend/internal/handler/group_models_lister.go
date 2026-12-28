package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// groupModelsLister 抽象一份模型清单来源。
//
// catalog 非 nil 时使用请求开始时加载的账号快照：可用渠道页要求每次请求都反映
// 账号配置的最新状态，不能复用 /v1/models 的短缓存。catalog 为 nil 时回落到
// GatewayService 的缓存清单，供 /v1/models 等既有调用方使用。
type groupModelsLister struct {
	gatewayService *service.GatewayService
	catalog        *service.GroupModelCatalog
}

func gatewayGroupModelsLister(gatewayService *service.GatewayService) groupModelsLister {
	return groupModelsLister{gatewayService: gatewayService}
}

func catalogGroupModelsLister(gatewayService *service.GatewayService, catalog *service.GroupModelCatalog) groupModelsLister {
	return groupModelsLister{gatewayService: gatewayService, catalog: catalog}
}

// models 返回分组在 platform 下可列出的模型，尚未套用分组模型白名单、也未展开
// Anthropic 长上下文变体；这两步由 groupListableModels 统一处理。
func (l groupModelsLister) models(ctx context.Context, groupID *int64, platform string) []string {
	if l.catalog != nil {
		models, _ := l.catalog.PlatformModels(platform)
		return models
	}
	if l.gatewayService == nil {
		return nil
	}
	return l.gatewayService.GetAvailableModels(ctx, groupID, platform)
}

// compositeModels 返回 composite 路由发现阶段在 platform 下的模型清单。没有
// catalog 时必须走 GetCompositePlatformModels，与 composite 归属解析保持同一
// 账号范围（shared simple mode 下不会扩到其他分组）。
func (l groupModelsLister) compositeModels(ctx context.Context, groupID *int64, platform string) []string {
	if l.catalog != nil {
		models, _ := l.catalog.PlatformModels(platform)
		return models
	}
	if l.gatewayService == nil {
		return nil
	}
	return l.gatewayService.GetCompositePlatformModels(ctx, groupID, platform)
}

// platform 返回分组在 platform 下的模型清单，以及该平台是否存在可调度账号。
// 账号存在但未声明映射时模型为 nil，调用方应回落平台默认列表。
func (l groupModelsLister) platform(ctx context.Context, groupID *int64, platform string) ([]string, bool) {
	if l.catalog != nil {
		return l.catalog.PlatformModels(platform)
	}
	if l.gatewayService == nil {
		return nil, false
	}
	models := l.gatewayService.GetAvailableModels(ctx, groupID, platform)
	if groupID == nil {
		// 全局清单没有分组维度可判断账号归属，有模型即视为有账号。
		return models, models != nil
	}
	_, hasAccounts := l.gatewayService.GetSchedulablePlatforms(ctx, groupID)[platform]
	return models, hasAccounts
}
