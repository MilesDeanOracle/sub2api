//go:build unit

package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type conversionSettingRepo struct {
	SettingRepository
	values map[string]string
}

func (r *conversionSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	value, ok := r.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return value, nil
}

func (r *conversionSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func newConversionTestAffiliateService(repo *conversionAffiliateRepoStub) *AffiliateService {
	settingSvc := NewSettingService(&conversionSettingRepo{values: map[string]string{
		SettingKeyAffiliateEnabled:    "true",
		SettingKeyAffiliateRebateRate: "20",
	}}, nil)
	return NewAffiliateService(repo, settingSvc, nil, nil)
}

type conversionAccrueCall struct {
	inviterID  int64
	inviteeID  int64
	amount     float64
	freeze     int
	orderID    *int64
	conversion *AffiliateRebateConversionSnapshot
}

type conversionAffiliateRepoStub struct {
	AffiliateRepository
	summaries    map[int64]*AffiliateSummary
	rule         *AffiliateRebateConversionRule
	ruleErr      error
	normalCalls  []conversionAccrueCall
	converted    []conversionAccrueCall
	accruedTotal float64
}

func (r *conversionAffiliateRepoStub) EnsureUserAffiliate(_ context.Context, userID int64) (*AffiliateSummary, error) {
	if summary, ok := r.summaries[userID]; ok {
		return summary, nil
	}
	return nil, ErrUserNotFound
}

func (r *conversionAffiliateRepoStub) GetEnabledRebateConversionRule(_ context.Context, inviterUserID int64) (*AffiliateRebateConversionRule, error) {
	if r.ruleErr != nil {
		return nil, r.ruleErr
	}
	if r.rule == nil || r.rule.UserID != inviterUserID || !r.rule.Enabled {
		return nil, nil
	}
	return r.rule, nil
}

func (r *conversionAffiliateRepoStub) AccrueQuota(_ context.Context, inviterID, inviteeUserID int64, amount float64, freezeHours int, sourceOrderID *int64) (bool, error) {
	r.normalCalls = append(r.normalCalls, conversionAccrueCall{
		inviterID: inviterID, inviteeID: inviteeUserID, amount: amount, freeze: freezeHours, orderID: sourceOrderID,
	})
	r.accruedTotal += amount
	return true, nil
}

func (r *conversionAffiliateRepoStub) AccrueQuotaWithConversion(_ context.Context, inviterID, inviteeUserID int64, amount float64, freezeHours int, sourceOrderID *int64, conversion *AffiliateRebateConversionSnapshot) (bool, error) {
	r.converted = append(r.converted, conversionAccrueCall{
		inviterID: inviterID, inviteeID: inviteeUserID, amount: amount, freeze: freezeHours, orderID: sourceOrderID, conversion: conversion,
	})
	r.accruedTotal += amount
	return true, nil
}

func conversionStubRepo(rule *AffiliateRebateConversionRule) *conversionAffiliateRepoStub {
	inviter := int64(100)
	now := time.Now().Add(-24 * time.Hour)
	return &conversionAffiliateRepoStub{
		summaries: map[int64]*AffiliateSummary{
			200: {UserID: 200, AffCode: "INVITEE", InviterID: &inviter, CreatedAt: now},
			100: {UserID: 100, AffCode: "INVITER", CreatedAt: now},
		},
		rule: rule,
	}
}

func TestConvertAffiliateRebateBase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		base    float64
		percent float64
		want    float64
	}{
		{name: "below threshold unchanged", base: 5, percent: 10, want: 5},
		{name: "just below threshold unchanged", base: 9.99, percent: 10, want: 9.99},
		{name: "threshold converts to one", base: 10, percent: 10, want: 1},
		{name: "round down", base: 23, percent: 10, want: 2},
		{name: "round half up", base: 25, percent: 10, want: 3},
		{name: "round half up 35", base: 35, percent: 10, want: 4},
		{name: "configurable percent", base: 23, percent: 20, want: 5},
		{name: "zero percent clamps to zero", base: 10, percent: 0, want: 0},
		{name: "hundred percent keeps base", base: 10, percent: 100, want: 10},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.InDelta(t, tc.want, convertAffiliateRebateBase(tc.base, tc.percent, AffiliateRebateConversionDefaultThreshold), 1e-9)
		})
	}
}

func TestAffiliateRebateConversionService_Validation(t *testing.T) {
	t.Parallel()
	svc := NewAffiliateRebateConversionService(nil)
	valid := AffiliateRebateConversionRuleInput{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10}
	require.NoError(t, validateAffiliateRebateConversionRuleInput(valid))
	for _, input := range []AffiliateRebateConversionRuleInput{
		{Enabled: true, ConversionPercent: -0.01, ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 100.01, ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10.123, ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: -1, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 100.01, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 10.123, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: math.NaN(), ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 0},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: -1},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10.123},
	} {
		require.Error(t, validateAffiliateRebateConversionRuleInput(input))
	}
	_, err := svc.SaveRule(context.Background(), 1, valid, 1)
	require.Error(t, err)
}

func TestAccrueInviteRebate_AppliesConversion(t *testing.T) {
	t.Parallel()
	rule := &AffiliateRebateConversionRule{UserID: 100, Enabled: true, ConversionPercent: 10, ProbabilityPercent: 100}
	repo := conversionStubRepo(rule)
	svc := newConversionTestAffiliateService(repo)

	orderID := int64(55)
	rebate, err := svc.AccrueInviteRebateForOrder(context.Background(), 200, 23, &orderID)
	require.NoError(t, err)
	// 23 * 10% = 2.3 -> 2; 2 * 20% = 0.4
	require.InDelta(t, 0.4, rebate, 1e-9)
	require.Empty(t, repo.normalCalls)
	require.Len(t, repo.converted, 1)
	call := repo.converted[0]
	require.Equal(t, int64(100), call.inviterID)
	require.Equal(t, int64(200), call.inviteeID)
	require.InDelta(t, 0.4, call.amount, 1e-9)
	require.NotNil(t, call.conversion)
	require.InDelta(t, 23, call.conversion.OriginalBaseAmount, 1e-9)
	require.InDelta(t, 2, call.conversion.ConvertedBaseAmount, 1e-9)
	require.InDelta(t, 10, call.conversion.ConversionPercent, 1e-9)
	require.InDelta(t, 100, call.conversion.ProbabilityPercent, 1e-9)
	require.InDelta(t, 20, call.conversion.RebateRatePercent, 1e-9)
	require.Equal(t, AffiliateRebateSourcePaymentOrder, call.conversion.Source.Type)
	require.NotNil(t, call.conversion.Source.OrderID)
	require.Equal(t, orderID, *call.conversion.Source.OrderID)
}

func TestAccrueInviteRebate_ThresholdBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		base      float64
		want      float64
		converted bool
	}{
		{base: 5, want: 1, converted: false},        // 5 * 20%
		{base: 9.99, want: 1.998, converted: false}, // 9.99 * 20%
		{base: 10, want: 0.2, converted: true},      // 10 -> 1; 1 * 20%
		{base: 35, want: 0.8, converted: true},      // 35 -> 4; 4 * 20%
	} {
		rule := &AffiliateRebateConversionRule{UserID: 100, Enabled: true, ConversionPercent: 10, ProbabilityPercent: 100}
		repo := conversionStubRepo(rule)
		svc := newConversionTestAffiliateService(repo)
		rebate, err := svc.AccrueInviteRebate(context.Background(), 200, tc.base)
		require.NoError(t, err)
		require.InDelta(t, tc.want, rebate, 1e-9, "base %v", tc.base)
		if tc.converted {
			require.Len(t, repo.converted, 1, "base %v", tc.base)
			require.Empty(t, repo.normalCalls, "base %v", tc.base)
		} else {
			require.Empty(t, repo.converted, "base %v", tc.base)
			require.Len(t, repo.normalCalls, 1, "base %v", tc.base)
		}
	}
}

func TestAccrueInviteRebate_ConfigurableThreshold(t *testing.T) {
	t.Parallel()
	rule := &AffiliateRebateConversionRule{
		UserID:             100,
		Enabled:            true,
		ConversionPercent:  10,
		ProbabilityPercent: 100,
		ThresholdAmount:    20,
	}
	repo := conversionStubRepo(rule)
	svc := newConversionTestAffiliateService(repo)

	// Below the custom threshold: no conversion, original base * 20%.
	rebate, err := svc.AccrueInviteRebate(context.Background(), 200, 15)
	require.NoError(t, err)
	require.InDelta(t, 3, rebate, 1e-9)
	require.Empty(t, repo.converted)
	require.Len(t, repo.normalCalls, 1)

	// At/above the custom threshold: 23 * 10% -> 2; 2 * 20% -> 0.4.
	rebate, err = svc.AccrueInviteRebate(context.Background(), 200, 23)
	require.NoError(t, err)
	require.InDelta(t, 0.4, rebate, 1e-9)
	require.Len(t, repo.converted, 1)
	require.InDelta(t, 2, repo.converted[0].conversion.ConvertedBaseAmount, 1e-9)
}

func TestAccrueInviteRebate_ProbabilityLottery(t *testing.T) {
	t.Parallel()
	rule := &AffiliateRebateConversionRule{UserID: 100, Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50}
	repo := conversionStubRepo(rule)
	svc := newConversionTestAffiliateService(repo)
	rolls := []float64{49.99, 50, 50, 49.99}
	idx := 0
	svc.rebateConversionRoll = func() float64 {
		v := rolls[idx%len(rolls)]
		idx++
		return v
	}

	for i := 0; i < len(rolls); i++ {
		_, err := svc.AccrueInviteRebate(context.Background(), 200, 20)
		require.NoError(t, err)
	}
	require.Len(t, repo.converted, 2)
	require.Len(t, repo.normalCalls, 2)
	// Probability boundaries: 0 never converts, 100 always converts.
	for _, tc := range []struct {
		probability float64
		roll        float64
		wantConvert bool
	}{
		{probability: 0, roll: 0, wantConvert: false},
		{probability: 100, roll: 99.99, wantConvert: true},
	} {
		ruleCopy := *rule
		ruleCopy.ProbabilityPercent = tc.probability
		repoCopy := conversionStubRepo(&ruleCopy)
		svcCopy := newConversionTestAffiliateService(repoCopy)
		svcCopy.rebateConversionRoll = func() float64 { return tc.roll }
		_, err := svcCopy.AccrueInviteRebate(context.Background(), 200, 20)
		require.NoError(t, err)
		if tc.wantConvert {
			require.Len(t, repoCopy.converted, 1)
		} else {
			require.Empty(t, repoCopy.converted)
			require.Len(t, repoCopy.normalCalls, 1)
		}
	}
}

func TestAccrueInviteRebate_RuleScopeAndDisabled(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		rule *AffiliateRebateConversionRule
	}{
		{name: "no rule", rule: nil},
		{name: "disabled rule", rule: &AffiliateRebateConversionRule{UserID: 100, Enabled: false, ConversionPercent: 10, ProbabilityPercent: 100}},
		{name: "other user rule", rule: &AffiliateRebateConversionRule{UserID: 999, Enabled: true, ConversionPercent: 10, ProbabilityPercent: 100}},
	} {
		repo := conversionStubRepo(tc.rule)
		svc := newConversionTestAffiliateService(repo)
		rebate, err := svc.AccrueInviteRebate(context.Background(), 200, 23)
		require.NoError(t, err, tc.name)
		require.InDelta(t, 4.6, rebate, 1e-9, tc.name)
		require.Empty(t, repo.converted, tc.name)
		require.Len(t, repo.normalCalls, 1, tc.name)
	}
}

func TestAccrueInviteRebate_ZeroConvertedBaseSkipsAccrual(t *testing.T) {
	t.Parallel()
	rule := &AffiliateRebateConversionRule{UserID: 100, Enabled: true, ConversionPercent: 0, ProbabilityPercent: 100}
	repo := conversionStubRepo(rule)
	svc := newConversionTestAffiliateService(repo)
	rebate, err := svc.AccrueInviteRebate(context.Background(), 200, 10)
	require.NoError(t, err)
	require.Zero(t, rebate)
	require.Empty(t, repo.converted)
	require.Empty(t, repo.normalCalls)
}

func TestAccrueInviteRebate_ConversionRuleLookupError(t *testing.T) {
	t.Parallel()
	repo := conversionStubRepo(nil)
	repo.ruleErr = errors.New("lookup failed")
	svc := newConversionTestAffiliateService(repo)
	_, err := svc.AccrueInviteRebate(context.Background(), 200, 20)
	require.Error(t, err)
	require.Empty(t, repo.normalCalls)
	require.Empty(t, repo.converted)
}

type conversionCRUDRepoStub struct {
	AffiliateRebateConversionRepository
	users          map[int64]bool
	rules          map[int64]*AffiliateRebateConversionRule
	upsertCalls    int
	deleteCalls    int
	listLogsCalls  int
	lastRuleFilter AffiliateRebateConversionRuleFilter
	lastLogFilter  AffiliateRebateConversionLogFilter
}

func newConversionCRUDRepoStub() *conversionCRUDRepoStub {
	return &conversionCRUDRepoStub{
		users: map[int64]bool{},
		rules: map[int64]*AffiliateRebateConversionRule{},
	}
}

func (r *conversionCRUDRepoStub) UserExists(_ context.Context, userID int64) (bool, error) {
	return r.users[userID], nil
}

func (r *conversionCRUDRepoStub) ListRebateConversionRules(_ context.Context, filter AffiliateRebateConversionRuleFilter) ([]AffiliateRebateConversionRule, int64, error) {
	r.lastRuleFilter = filter
	items := make([]AffiliateRebateConversionRule, 0, len(r.rules))
	for _, rule := range r.rules {
		items = append(items, *rule)
	}
	return items, int64(len(items)), nil
}

func (r *conversionCRUDRepoStub) UpsertRebateConversionRule(_ context.Context, userID int64, input AffiliateRebateConversionRuleInput, _ int64) (*AffiliateRebateConversionRule, error) {
	r.upsertCalls++
	rule := &AffiliateRebateConversionRule{
		UserID:             userID,
		Enabled:            input.Enabled,
		ConversionPercent:  input.ConversionPercent,
		ProbabilityPercent: input.ProbabilityPercent,
		ThresholdAmount:    input.ThresholdAmount,
	}
	r.rules[userID] = rule
	return rule, nil
}

func (r *conversionCRUDRepoStub) DeleteRebateConversionRule(_ context.Context, userID int64) (bool, error) {
	r.deleteCalls++
	if _, ok := r.rules[userID]; !ok {
		return false, nil
	}
	delete(r.rules, userID)
	return true, nil
}

func (r *conversionCRUDRepoStub) ListRebateConversionLogs(_ context.Context, filter AffiliateRebateConversionLogFilter) ([]AffiliateRebateConversionLog, int64, error) {
	r.listLogsCalls++
	r.lastLogFilter = filter
	return nil, 0, nil
}

func TestAffiliateRebateConversionService_RuleCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newConversionCRUDRepoStub()
	repo.users[42] = true
	svc := NewAffiliateRebateConversionService(repo)

	input := AffiliateRebateConversionRuleInput{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10}
	_, err := svc.SaveRule(ctx, 99, input, 1)
	require.ErrorIs(t, err, ErrUserNotFound)
	require.Zero(t, repo.upsertCalls)

	rule, err := svc.SaveRule(ctx, 42, input, 1)
	require.NoError(t, err)
	require.Equal(t, int64(42), rule.UserID)
	require.InDelta(t, 10, rule.ConversionPercent, 1e-9)
	require.InDelta(t, 10, rule.ThresholdAmount, 1e-9)

	updatedInput := AffiliateRebateConversionRuleInput{Enabled: false, ConversionPercent: 25.5, ProbabilityPercent: 0, ThresholdAmount: 20.5}
	_, err = svc.SaveRule(ctx, 42, updatedInput, 2)
	require.NoError(t, err)
	require.Equal(t, 2, repo.upsertCalls)
	require.Len(t, repo.rules, 1, "saving the same user must overwrite the existing rule")
	require.False(t, repo.rules[42].Enabled)
	require.InDelta(t, 25.5, repo.rules[42].ConversionPercent, 1e-9)
	require.InDelta(t, 0, repo.rules[42].ProbabilityPercent, 1e-9)
	require.InDelta(t, 20.5, repo.rules[42].ThresholdAmount, 1e-9)

	_, total, err := svc.ListRules(ctx, AffiliateRebateConversionRuleFilter{Page: 0, PageSize: 500, Search: "  alice  "})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, 1, repo.lastRuleFilter.Page)
	require.Equal(t, affiliateRebateConversionMaxPageSize, repo.lastRuleFilter.PageSize)
	require.Equal(t, "alice", repo.lastRuleFilter.Search)

	require.NoError(t, svc.DeleteRule(ctx, 42))
	require.Empty(t, repo.rules)
	require.ErrorIs(t, svc.DeleteRule(ctx, 42), ErrAffiliateConversionRuleNotFound)

	_, err = svc.SaveRule(ctx, 0, input, 1)
	require.Error(t, err)
	require.Error(t, svc.DeleteRule(ctx, 0))
}

func TestAffiliateRebateConversionService_LogsValidationAndNormalization(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newConversionCRUDRepoStub()
	svc := NewAffiliateRebateConversionService(repo)

	_, _, err := svc.ListLogs(ctx, AffiliateRebateConversionLogFilter{SourceType: "bogus"})
	require.Error(t, err)
	require.Zero(t, repo.listLogsCalls)

	_, _, err = svc.ListLogs(ctx, AffiliateRebateConversionLogFilter{
		Page:       0,
		PageSize:   0,
		Search:     "  bob  ",
		SourceType: " redeem_code ",
		SortBy:     " rebate_amount ",
	})
	require.NoError(t, err)
	require.Equal(t, 1, repo.lastLogFilter.Page)
	require.Equal(t, affiliateRebateConversionDefaultPageSize, repo.lastLogFilter.PageSize)
	require.Equal(t, "bob", repo.lastLogFilter.Search)
	require.Equal(t, AffiliateRebateSourceRedeemCode, repo.lastLogFilter.SourceType)
	require.Equal(t, "rebate_amount", repo.lastLogFilter.SortBy)
}

func TestAffiliateRebateConversionService_BoundaryValidation(t *testing.T) {
	t.Parallel()
	for _, input := range []AffiliateRebateConversionRuleInput{
		{Enabled: true, ConversionPercent: 0, ProbabilityPercent: 0, ThresholdAmount: 0.01},
		{Enabled: true, ConversionPercent: 100, ProbabilityPercent: 100, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 99.99, ProbabilityPercent: 0.01, ThresholdAmount: 999.99},
	} {
		require.NoError(t, validateAffiliateRebateConversionRuleInput(input), "%+v", input)
	}
	for _, input := range []AffiliateRebateConversionRuleInput{
		{Enabled: true, ConversionPercent: 0.001, ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 0.001, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10.005, ProbabilityPercent: 50, ThresholdAmount: 10},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 0},
		{Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10.005},
	} {
		require.Error(t, validateAffiliateRebateConversionRuleInput(input), "%+v", input)
	}
}
