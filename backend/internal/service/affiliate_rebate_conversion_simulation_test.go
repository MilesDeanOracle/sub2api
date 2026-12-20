//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func newSimulationTestService(amounts []float64, rolls []float64) *AffiliateRebateConversionService {
	svc := NewAffiliateRebateConversionService(nil)
	amountIndex := 0
	rollIndex := 0
	svc.simulationAmount = func() float64 {
		v := amounts[amountIndex%len(amounts)]
		amountIndex++
		return v
	}
	svc.simulationRoll = func() float64 {
		v := rolls[rollIndex%len(rolls)]
		rollIndex++
		return v
	}
	return svc
}

func TestAffiliateRebateSimulation_ConversionExamplesAndSummary(t *testing.T) {
	t.Parallel()
	svc := newSimulationTestService([]float64{5, 9.99, 10, 23, 35}, []float64{99})
	result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		UserID:             42,
		ConversionPercent:  10,
		ProbabilityPercent: 100,
		ThresholdAmount:    10,
		Count:              5,
	})
	require.NoError(t, err)
	require.Equal(t, int64(42), result.UserID)
	require.Len(t, result.Items, 5)

	wantConverted := []float64{5, 9.99, 1, 2, 4}
	wantRebate := []float64{1, 1.998, 0.2, 0.4, 0.8}
	wantStatus := []string{
		AffiliateRebateSimulationStatusBelowThreshold,
		AffiliateRebateSimulationStatusBelowThreshold,
		AffiliateRebateSimulationStatusConverted,
		AffiliateRebateSimulationStatusConverted,
		AffiliateRebateSimulationStatusConverted,
	}
	for i, item := range result.Items {
		require.Equal(t, i+1, item.Index)
		require.InDelta(t, wantConverted[i], item.ConvertedBaseAmount, 1e-9, "item %d", i)
		require.InDelta(t, AffiliateRebateRateDefault, item.RebateRatePercent, 1e-9, "item %d", i)
		require.InDelta(t, wantRebate[i], item.RebateAmount, 1e-9, "item %d", i)
		require.Equal(t, wantStatus[i], item.Status, "item %d", i)
	}
	require.False(t, result.Items[0].ConversionEligible)
	require.False(t, result.Items[1].ConversionEligible)
	require.True(t, result.Items[2].ConversionEligible)
	require.True(t, result.Items[2].Converted)

	summary := result.Summary
	require.Equal(t, 5, summary.Count)
	require.Equal(t, 3, summary.EligibleCount)
	require.Equal(t, 2, summary.BelowThresholdCount)
	require.Equal(t, 3, summary.ConvertedCount)
	require.Equal(t, 0, summary.ProbabilityMissedCount)
	require.Equal(t, 0, summary.ZeroBaseCount)
	require.InDelta(t, 82.99, summary.OriginalBaseTotal, 1e-9)
	require.InDelta(t, 21.99, summary.ConvertedBaseTotal, 1e-9)
	require.InDelta(t, 61, summary.ReductionTotal, 1e-9)
	require.InDelta(t, 100, summary.ActualConversionRate, 1e-9)
	require.InDelta(t, 60, summary.OverallConversionRate, 1e-9)
	require.InDelta(t, 100, summary.ConfiguredProbabilityPercent, 1e-9)
	require.InDelta(t, 10, summary.ThresholdAmount, 1e-9)
	require.InDelta(t, 0, summary.ProbabilityDeviationPercent, 1e-9)
	require.InDelta(t, 16.6, summary.AverageRechargeAmount, 1e-9)
	require.InDelta(t, 73.50, summary.ReductionRate, 0.01)
	require.InDelta(t, AffiliateRebateRateDefault, summary.RebateRatePercent, 1e-9)
	require.InDelta(t, 4.398, summary.RebateAmountTotal, 1e-9)

	require.Equal(t, AffiliateRebateSimulationVerdictInsufficientSample, result.Report.Verdict)
	require.False(t, result.Report.SampleSufficient)
}

func TestAffiliateRebateSimulation_ProbabilityLotteryPerAccrual(t *testing.T) {
	t.Parallel()
	svc := newSimulationTestService([]float64{20}, []float64{49.99, 50, 50, 49.99})
	result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		ConversionPercent:  10,
		ProbabilityPercent: 50,
		ThresholdAmount:    10,
		Count:              4,
	})
	require.NoError(t, err)
	require.Len(t, result.Items, 4)
	require.True(t, result.Items[0].Converted)
	require.Equal(t, AffiliateRebateSimulationStatusConverted, result.Items[0].Status)
	require.False(t, result.Items[1].Converted)
	require.Equal(t, AffiliateRebateSimulationStatusProbabilityMissed, result.Items[1].Status)
	require.False(t, result.Items[2].Converted)
	require.True(t, result.Items[3].Converted)
	require.InDelta(t, 2, result.Summary.ConvertedCount, 0)
	require.InDelta(t, 2, result.Summary.ProbabilityMissedCount, 0)
	require.InDelta(t, 50, result.Summary.ActualConversionRate, 1e-9)
	require.InDelta(t, 50, result.Summary.OverallConversionRate, 1e-9)
}

func TestAffiliateRebateSimulation_ProbabilityBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		probability float64
		rolls       []float64
		wantCount   int
	}{
		{name: "zero never converts", probability: 0, rolls: []float64{0}, wantCount: 0},
		{name: "hundred always converts", probability: 100, rolls: []float64{99.99}, wantCount: 3},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newSimulationTestService([]float64{20, 10, 35}, tc.rolls)
			result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
				ConversionPercent:  10,
				ProbabilityPercent: tc.probability,
				ThresholdAmount:    10,
				Count:              3,
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantCount, result.Summary.ConvertedCount)
			for _, item := range result.Items {
				if tc.wantCount == 0 {
					require.False(t, item.Converted)
					require.Equal(t, AffiliateRebateSimulationStatusProbabilityMissed, item.Status)
				} else {
					require.True(t, item.Converted)
					require.Equal(t, AffiliateRebateSimulationStatusConverted, item.Status)
				}
			}
		})
	}
}

func TestAffiliateRebateSimulation_ConvertedToZero(t *testing.T) {
	t.Parallel()
	svc := newSimulationTestService([]float64{10}, []float64{0})
	result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		ConversionPercent:  1,
		ProbabilityPercent: 100,
		ThresholdAmount:    10,
		Count:              1,
	})
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	item := result.Items[0]
	require.True(t, item.Converted)
	require.Equal(t, AffiliateRebateSimulationStatusConvertedToZero, item.Status)
	require.Zero(t, item.ConvertedBaseAmount)
	require.Zero(t, item.RebateAmount)
	require.InDelta(t, 10, item.ReductionAmount, 1e-9)
	require.Equal(t, 1, result.Summary.ConvertedCount)
	require.Equal(t, 1, result.Summary.ZeroBaseCount)
	require.Zero(t, result.Summary.ConvertedBaseTotal)
	require.Zero(t, result.Summary.RebateAmountTotal)
	require.InDelta(t, 10, result.Summary.ReductionTotal, 1e-9)
}

type simulationRateRepoStub struct {
	AffiliateRebateConversionRepository
	rate float64
	err  error
}

func (r *simulationRateRepoStub) GetAffiliateRebateRatePercent(context.Context, int64) (float64, error) {
	return r.rate, r.err
}

func TestAffiliateRebateSimulation_UsesEffectiveRebateRate(t *testing.T) {
	t.Parallel()
	svc := newSimulationTestService([]float64{23}, []float64{0})
	svc.repo = &simulationRateRepoStub{rate: 25}
	result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		UserID:             42,
		ConversionPercent:  10,
		ProbabilityPercent: 100,
		ThresholdAmount:    10,
		Count:              1,
	})
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	// 23 -> converted base 2; rebate = 2 * 25% = 0.5.
	require.InDelta(t, 25, result.Items[0].RebateRatePercent, 1e-9)
	require.InDelta(t, 0.5, result.Items[0].RebateAmount, 1e-9)
	require.InDelta(t, 25, result.Summary.RebateRatePercent, 1e-9)
	require.InDelta(t, 0.5, result.Summary.RebateAmountTotal, 1e-9)

	// Out-of-range rates are clamped to the documented [0, 100] bounds.
	svc.repo = &simulationRateRepoStub{rate: 150}
	result, err = svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		ConversionPercent:  100,
		ProbabilityPercent: 100,
		ThresholdAmount:    10,
		Count:              1,
	})
	require.NoError(t, err)
	require.InDelta(t, AffiliateRebateRateMax, result.Items[0].RebateRatePercent, 1e-9)
	require.InDelta(t, 23, result.Items[0].RebateAmount, 1e-9)

	svc.repo = &simulationRateRepoStub{err: errors.New("rate lookup failed")}
	_, err = svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
		ConversionPercent:  10,
		ProbabilityPercent: 100,
		ThresholdAmount:    10,
		Count:              1,
	})
	require.ErrorContains(t, err, "rate lookup failed")
}

func TestAffiliateRebateSimulation_ReportVerdicts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		rolls         []float64
		probability   float64
		count         int
		wantVerdict   string
		wantSuff      bool
		wantDeviation float64
	}{
		{name: "insufficient sample", rolls: []float64{10, 10}, probability: 50, count: 2, wantVerdict: AffiliateRebateSimulationVerdictInsufficientSample, wantSuff: false, wantDeviation: 50},
		{name: "normal within tolerance", rolls: []float64{10, 10, 10, 10, 10, 90, 90, 90, 90, 90}, probability: 50, count: 10, wantVerdict: AffiliateRebateSimulationVerdictNormal, wantSuff: true, wantDeviation: 0},
		{name: "high actual rate", rolls: []float64{10}, probability: 50, count: 10, wantVerdict: AffiliateRebateSimulationVerdictHigh, wantSuff: true, wantDeviation: 50},
		{name: "low actual rate", rolls: []float64{90}, probability: 50, count: 10, wantVerdict: AffiliateRebateSimulationVerdictLow, wantSuff: true, wantDeviation: -50},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newSimulationTestService([]float64{20}, tc.rolls)
			result, err := svc.Simulate(context.Background(), AffiliateRebateSimulationInput{
				ConversionPercent:  10,
				ProbabilityPercent: tc.probability,
				ThresholdAmount:    10,
				Count:              tc.count,
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantVerdict, result.Report.Verdict)
			require.Equal(t, tc.wantSuff, result.Report.SampleSufficient)
			require.InDelta(t, tc.wantDeviation, result.Report.DeviationPercent, 1e-9)
			require.InDelta(t, affiliateRebateSimulationDeviationTolerance, result.Report.TolerancePercent, 1e-9)
		})
	}
}

func TestAffiliateRebateSimulation_Validation(t *testing.T) {
	t.Parallel()
	svc := NewAffiliateRebateConversionService(nil)
	valid := AffiliateRebateSimulationInput{ConversionPercent: 10, ProbabilityPercent: 50, Count: 10, ThresholdAmount: 10}
	_, err := svc.Simulate(context.Background(), valid)
	require.NoError(t, err)

	for _, input := range []AffiliateRebateSimulationInput{
		{ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 0},
		{ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 1001},
		{UserID: -1, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 1},
		{ConversionPercent: -1, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 1},
		{ConversionPercent: 101, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 1},
		{ConversionPercent: 10, ProbabilityPercent: 101, ThresholdAmount: 10, Count: 1},
		{ConversionPercent: 10.123, ProbabilityPercent: 50, ThresholdAmount: 10, Count: 1},
		{ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 0, Count: 1},
		{ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: -1, Count: 1},
		{ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10.123, Count: 1},
	} {
		_, err := svc.Simulate(context.Background(), input)
		require.Error(t, err, "%+v", input)
	}
}
