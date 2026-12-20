package service

import (
	"context"
	cryptorand "crypto/rand"
	"math"
	"math/big"
	mathrand "math/rand"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	AffiliateRebateSimulationMinCount     = 1
	AffiliateRebateSimulationMaxCount     = 1000
	AffiliateRebateSimulationDefaultCount = 100
	AffiliateRebateSimulationMinAmount    = 1.0
	AffiliateRebateSimulationMaxAmount    = 100.0

	affiliateRebateSimulationSampleSufficientEligible = 10
	affiliateRebateSimulationDeviationTolerance       = 10.0
)

const (
	AffiliateRebateSimulationStatusBelowThreshold    = "below_threshold"
	AffiliateRebateSimulationStatusProbabilityMissed = "probability_missed"
	AffiliateRebateSimulationStatusConverted         = "converted"
	AffiliateRebateSimulationStatusConvertedToZero   = "converted_to_zero"
)

const (
	AffiliateRebateSimulationVerdictNormal             = "normal"
	AffiliateRebateSimulationVerdictHigh               = "high"
	AffiliateRebateSimulationVerdictLow                = "low"
	AffiliateRebateSimulationVerdictInsufficientSample = "insufficient_sample"
)

// AffiliateRebateSimulationInput drives a read-only simulation of one rule.
// Recharge amounts are generated uniformly in [1, 100].
type AffiliateRebateSimulationInput struct {
	UserID             int64
	ConversionPercent  float64
	ProbabilityPercent float64
	ThresholdAmount    float64
	Count              int
}

// AffiliateRebateSimulationItem is one simulated recharge result.
type AffiliateRebateSimulationItem struct {
	Index               int     `json:"index"`
	RechargeAmount      float64 `json:"recharge_amount"`
	ConversionEligible  bool    `json:"conversion_eligible"`
	Converted           bool    `json:"converted"`
	Status              string  `json:"status"`
	ConvertedBaseAmount float64 `json:"converted_base_amount"`
	ReductionAmount     float64 `json:"reduction_amount"`
	ConversionPercent   float64 `json:"conversion_percent"`
	ProbabilityPercent  float64 `json:"probability_percent"`
	RebateRatePercent   float64 `json:"rebate_rate_percent"`
	RebateAmount        float64 `json:"rebate_amount"`
}

// AffiliateRebateSimulationSummary aggregates the simulated samples.
type AffiliateRebateSimulationSummary struct {
	Count                        int     `json:"count"`
	EligibleCount                int     `json:"eligible_count"`
	BelowThresholdCount          int     `json:"below_threshold_count"`
	ConvertedCount               int     `json:"converted_count"`
	ProbabilityMissedCount       int     `json:"probability_missed_count"`
	ZeroBaseCount                int     `json:"zero_base_count"`
	OriginalBaseTotal            float64 `json:"original_base_total"`
	ConvertedBaseTotal           float64 `json:"converted_base_total"`
	ReductionTotal               float64 `json:"reduction_total"`
	ReductionRate                float64 `json:"reduction_rate"`
	AverageRechargeAmount        float64 `json:"average_recharge_amount"`
	ActualConversionRate         float64 `json:"actual_conversion_rate"`
	OverallConversionRate        float64 `json:"overall_conversion_rate"`
	ConfiguredConversionPercent  float64 `json:"configured_conversion_percent"`
	ConfiguredProbabilityPercent float64 `json:"configured_probability_percent"`
	ProbabilityDeviationPercent  float64 `json:"probability_deviation_percent"`
	ThresholdAmount              float64 `json:"threshold_amount"`
	RebateRatePercent            float64 `json:"rebate_rate_percent"`
	RebateAmountTotal            float64 `json:"rebate_amount_total"`
}

// AffiliateRebateSimulationReport turns the summary into a verdict that the
// frontend renders as the human-readable report.
type AffiliateRebateSimulationReport struct {
	SampleSufficient bool    `json:"sample_sufficient"`
	Verdict          string  `json:"verdict"`
	DeviationPercent float64 `json:"deviation_percent"`
	TolerancePercent float64 `json:"tolerance_percent"`
}

// AffiliateRebateSimulationResult is returned by the simulate API. Nothing is
// persisted and no ledger rows are created.
type AffiliateRebateSimulationResult struct {
	UserID  int64                            `json:"user_id,omitempty"`
	Items   []AffiliateRebateSimulationItem  `json:"items"`
	Summary AffiliateRebateSimulationSummary `json:"summary"`
	Report  AffiliateRebateSimulationReport  `json:"report"`
}

// affiliateRebateRateProvider is an optional repository capability used by the
// simulation to resolve the inviter's effective rebate rate (custom rate first,
// then the global setting, then the documented default).
type affiliateRebateRateProvider interface {
	GetAffiliateRebateRatePercent(ctx context.Context, userID int64) (float64, error)
}

func randomAffiliateSimulationAmount() float64 {
	n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(9901))
	if err != nil {
		return mathrand.Float64()*99 + 1
	}
	return float64(100+n.Int64()) / 100
}

func (s *AffiliateRebateConversionService) nextSimulationAmount() float64 {
	value := randomAffiliateSimulationAmount()
	if s != nil && s.simulationAmount != nil {
		value = s.simulationAmount()
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return AffiliateRebateSimulationMinAmount
	}
	if value < AffiliateRebateSimulationMinAmount {
		value = AffiliateRebateSimulationMinAmount
	}
	if value > AffiliateRebateSimulationMaxAmount {
		value = AffiliateRebateSimulationMaxAmount
	}
	return roundTo(value, 2)
}

func (s *AffiliateRebateConversionService) nextSimulationRoll() float64 {
	if s != nil && s.simulationRoll != nil {
		return s.simulationRoll()
	}
	return randomAffiliateRebateRoll()
}

func simulationConversionHits(probability, roll float64) bool {
	if probability <= AffiliateRebateConversionProbabilityMin {
		return false
	}
	if probability >= AffiliateRebateConversionProbabilityMax {
		return true
	}
	return roll < probability
}

func (s *AffiliateRebateConversionService) nextSimulationHit(probability float64) bool {
	if probability <= AffiliateRebateConversionProbabilityMin {
		return false
	}
	if probability >= AffiliateRebateConversionProbabilityMax {
		return true
	}
	return simulationConversionHits(probability, s.nextSimulationRoll())
}

// Simulate runs a read-only Monte Carlo simulation using the exact conversion
// formula and per-accrual lottery semantics used by the accrual path. It never
// writes rules, ledgers or conversion logs.
func (s *AffiliateRebateConversionService) Simulate(ctx context.Context, input AffiliateRebateSimulationInput) (*AffiliateRebateSimulationResult, error) {
	if input.UserID < 0 {
		return nil, infraerrors.BadRequest("INVALID_USER_ID", "Invalid user_id")
	}
	if input.Count < AffiliateRebateSimulationMinCount || input.Count > AffiliateRebateSimulationMaxCount {
		return nil, infraerrors.BadRequest("INVALID_SIMULATION_COUNT", "Simulation count must be between 1 and 1000")
	}
	if err := validateAffiliateRebateConversionRuleInput(AffiliateRebateConversionRuleInput{
		Enabled:            true,
		ConversionPercent:  input.ConversionPercent,
		ProbabilityPercent: input.ProbabilityPercent,
		ThresholdAmount:    input.ThresholdAmount,
	}); err != nil {
		return nil, err
	}

	rebateRatePercent := AffiliateRebateRateDefault
	if s != nil && s.repo != nil {
		if provider, ok := s.repo.(affiliateRebateRateProvider); ok {
			rate, err := provider.GetAffiliateRebateRatePercent(ctx, input.UserID)
			if err != nil {
				return nil, err
			}
			rebateRatePercent = clampAffiliateRebateRate(rate)
		}
	}

	items := make([]AffiliateRebateSimulationItem, 0, input.Count)
	summary := AffiliateRebateSimulationSummary{
		Count:                        input.Count,
		ConfiguredConversionPercent:  input.ConversionPercent,
		ConfiguredProbabilityPercent: input.ProbabilityPercent,
		ThresholdAmount:              input.ThresholdAmount,
		RebateRatePercent:            rebateRatePercent,
	}

	for i := 1; i <= input.Count; i++ {
		amount := s.nextSimulationAmount()
		item := AffiliateRebateSimulationItem{
			Index:               i,
			RechargeAmount:      amount,
			ConvertedBaseAmount: amount,
			ConversionPercent:   input.ConversionPercent,
			ProbabilityPercent:  input.ProbabilityPercent,
			RebateRatePercent:   rebateRatePercent,
		}

		if amount < input.ThresholdAmount {
			item.Status = AffiliateRebateSimulationStatusBelowThreshold
			summary.BelowThresholdCount++
		} else {
			item.ConversionEligible = true
			summary.EligibleCount++
			if !s.nextSimulationHit(input.ProbabilityPercent) {
				item.Status = AffiliateRebateSimulationStatusProbabilityMissed
				summary.ProbabilityMissedCount++
			} else {
				item.Converted = true
				summary.ConvertedCount++
				converted := convertAffiliateRebateBase(amount, input.ConversionPercent, input.ThresholdAmount)
				item.ConvertedBaseAmount = converted
				if converted <= 0 {
					item.Status = AffiliateRebateSimulationStatusConvertedToZero
					summary.ZeroBaseCount++
				} else {
					item.Status = AffiliateRebateSimulationStatusConverted
				}
			}
		}

		item.ReductionAmount = roundTo(amount-item.ConvertedBaseAmount, 8)
		item.RebateAmount = roundTo(item.ConvertedBaseAmount*(rebateRatePercent/100), 8)
		items = append(items, item)
		summary.OriginalBaseTotal = roundTo(summary.OriginalBaseTotal+amount, 8)
		summary.ConvertedBaseTotal = roundTo(summary.ConvertedBaseTotal+item.ConvertedBaseAmount, 8)
		summary.ReductionTotal = roundTo(summary.ReductionTotal+item.ReductionAmount, 8)
		summary.RebateAmountTotal = roundTo(summary.RebateAmountTotal+item.RebateAmount, 8)
	}

	if summary.Count > 0 {
		summary.AverageRechargeAmount = roundTo(summary.OriginalBaseTotal/float64(summary.Count), 2)
	}
	if summary.EligibleCount > 0 {
		summary.ActualConversionRate = roundTo(float64(summary.ConvertedCount)/float64(summary.EligibleCount)*100, 2)
	}
	if summary.Count > 0 {
		summary.OverallConversionRate = roundTo(float64(summary.ConvertedCount)/float64(summary.Count)*100, 2)
	}
	if summary.OriginalBaseTotal > 0 {
		summary.ReductionRate = roundTo(summary.ReductionTotal/summary.OriginalBaseTotal*100, 2)
	}
	summary.ProbabilityDeviationPercent = roundTo(summary.ActualConversionRate-input.ProbabilityPercent, 2)

	report := AffiliateRebateSimulationReport{
		SampleSufficient: summary.EligibleCount >= affiliateRebateSimulationSampleSufficientEligible,
		DeviationPercent: summary.ProbabilityDeviationPercent,
		TolerancePercent: affiliateRebateSimulationDeviationTolerance,
	}
	switch {
	case !report.SampleSufficient:
		report.Verdict = AffiliateRebateSimulationVerdictInsufficientSample
	case report.DeviationPercent > report.TolerancePercent:
		report.Verdict = AffiliateRebateSimulationVerdictHigh
	case report.DeviationPercent < -report.TolerancePercent:
		report.Verdict = AffiliateRebateSimulationVerdictLow
	default:
		report.Verdict = AffiliateRebateSimulationVerdictNormal
	}

	return &AffiliateRebateSimulationResult{
		UserID:  input.UserID,
		Items:   items,
		Summary: summary,
		Report:  report,
	}, nil
}
