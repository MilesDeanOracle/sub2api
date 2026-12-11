package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupFromServiceAdminIncludesPriceUnit(t *testing.T) {
	group := &service.Group{
		ID: 7, Name: "deepseek", Platform: service.PlatformOpenAI, Status: service.StatusActive, PriceUnit: "¥",
	}

	adminJSON, err := json.Marshal(GroupFromServiceAdmin(group))
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"price_unit":"¥"`)

	// 用户侧公共分组 DTO 仍不下发该展示字段，避免扩散到其它接口。
	userJSON, err := json.Marshal(GroupFromService(group))
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "price_unit")
}
