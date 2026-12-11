package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeGroupPriceUnit(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty keeps default", input: "", want: ""},
		{name: "trims surrounding spaces", input: "  ¥  ", want: "¥"},
		{name: "keeps suffix text", input: "元", want: "元"},
		{name: "allows multi-character units", input: "人民币元/次", want: "人民币元/次"},
		{name: "rejects over eight runes", input: "超过八个字符的单位", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeGroupPriceUnit(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestNormalizeGroupPriceUnitLimitsByRunes(t *testing.T) {
	// VARCHAR(8) 在 PostgreSQL 中按字符计数，中文单位不应按字节被误判。
	got, err := normalizeGroupPriceUnit(strings.Repeat("元", 8))
	require.NoError(t, err)
	require.Equal(t, strings.Repeat("元", 8), got)
}

func TestCloneGroupForDuplicateKeepsPriceUnit(t *testing.T) {
	source := &Group{ID: 7, Name: "deepseek", Platform: PlatformDeepseek, PriceUnit: "¥"}

	clone := cloneGroupForDuplicate(source, "op-1")

	require.Equal(t, "¥", clone.PriceUnit)
}
