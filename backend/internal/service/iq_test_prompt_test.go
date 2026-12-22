//go:build unit

package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRenderIQTestPromptTimeVariables(t *testing.T) {
	loc := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 1, 15, 9, 8, 7, 0, loc)
	got := renderIQTestPrompt(
		"${systime}|${date}|${time}|${weekday}|${season}|${timestamp}",
		now,
		loc,
	)
	want := "2026-01-15 09:08:07|2026-01-15|09:08:07|星期四|冬季|" + strconv.FormatInt(now.Unix(), 10)
	require.Equal(t, want, got)

	require.Equal(t, "2026-01-15 01:08:07", renderIQTestPrompt("${systime}", now, time.UTC))
	require.Equal(t, "2026-01-15 09:08:07", renderIQTestPrompt("${ systime }", now, loc))
}

func TestRenderIQTestPromptSeasons(t *testing.T) {
	expect := map[time.Month]string{
		time.January:   "冬季",
		time.February:  "冬季",
		time.March:     "春季",
		time.April:     "春季",
		time.May:       "春季",
		time.June:      "夏季",
		time.July:      "夏季",
		time.August:    "夏季",
		time.September: "秋季",
		time.October:   "秋季",
		time.November:  "秋季",
		time.December:  "冬季",
	}
	for month, season := range expect {
		now := time.Date(2026, month, 1, 12, 0, 0, 0, time.UTC)
		require.Equal(t, season, renderIQTestPrompt("${season}", now, time.UTC), "month %d", month)
	}
}

func TestRenderIQTestPromptRandomVariables(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 100; i++ {
		got := renderIQTestPrompt("${random}", now, time.UTC)
		n, err := strconv.Atoi(got)
		require.NoError(t, err)
		require.GreaterOrEqual(t, n, 1)
		require.LessOrEqual(t, n, 100)
	}
	require.Equal(t, "5", renderIQTestPrompt("${random:5-5}", now, time.UTC))
	require.Equal(t, "-3", renderIQTestPrompt("${random:-3--3}", now, time.UTC))
	for i := 0; i < 50; i++ {
		n, err := strconv.Atoi(renderIQTestPrompt("${random:10-20}", now, time.UTC))
		require.NoError(t, err)
		require.GreaterOrEqual(t, n, 10)
		require.LessOrEqual(t, n, 20)
	}
	options := map[string]bool{"红色": true, "蓝色": true, "绿色": true}
	for i := 0; i < 50; i++ {
		require.True(t, options[renderIQTestPrompt("${random:红色 | 蓝色 | 绿色}", now, time.UTC)])
	}
}

func TestRenderIQTestPromptUUIDVariable(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 50; i++ {
		got := renderIQTestPrompt("id-${uuid}", now, time.UTC)
		require.Regexp(t, `^id-[0-9a-f]{6}$`, got)
	}
}

func TestRenderIQTestPromptKeepsUnknownAndInvalidVariables(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for _, token := range []string{
		"${unknown}",
		"${random:}",
		"${random:10-1}",
		"${random:abc}",
	} {
		require.Equal(t, token, renderIQTestPrompt(token, now, time.UTC))
	}
}

func TestIQTestPromptForConfigRendersVariables(t *testing.T) {
	svc := &IQTestService{location: time.FixedZone("Asia/Shanghai", 8*3600)}
	got, err := svc.promptForConfig(&IQTestConfig{Prompt: "${season}", PromptMode: IQTestPromptModeFixed})
	require.NoError(t, err)
	require.Contains(t, []string{"春季", "夏季", "秋季", "冬季"}, got)

	got, err = svc.promptForConfig(&IQTestConfig{
		PromptMode:     IQTestPromptModeVariants,
		PromptVariants: []string{"variant-${random:7-7}"},
	})
	require.NoError(t, err)
	require.Equal(t, "variant-7", got)
}

func TestIQTestScheduledDecisionRendersPromptVariables(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _, _ := newIQTestFixture(t)
	cfg := &IQTestConfig{Prompt: "seed-${random:9-9}", PromptVersion: 4, PromptMode: IQTestPromptModeFixed}
	target := &IQTestTarget{
		ID: 1, GroupID: 12, APIKeyID: 88, Enabled: true,
		ModelPool: []IQTestModelPoolItem{{Model: "m1", ReasoningEffort: "low"}},
		Rotation:  IQTestRotationRoundRobin,
	}
	dec := svc.decide(ctx, cfg, target)
	require.Empty(t, dec.SkipReason)
	require.Equal(t, "seed-9", dec.ActualPrompt)
}
