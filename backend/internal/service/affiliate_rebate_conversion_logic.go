package service

import (
	"context"
	cryptorand "crypto/rand"
	"math"
	"math/big"
	mathrand "math/rand"

	"github.com/shopspring/decimal"
)

// affiliateAccrualConversionRepository is the small subset of the conversion
// repository needed on the accrual hot path. The real repository implements the
// full AffiliateRebateConversionRepository; keeping this narrower interface lets
// existing AffiliateRepository test stubs keep compiling.
type affiliateAccrualConversionRepository interface {
	GetEnabledRebateConversionRule(ctx context.Context, inviterUserID int64) (*AffiliateRebateConversionRule, error)
	AccrueQuotaWithConversion(ctx context.Context, inviterID, inviteeUserID int64, amount float64, freezeHours int, sourceOrderID *int64, conversion *AffiliateRebateConversionSnapshot) (bool, error)
}

func (s *AffiliateService) conversionRepository() affiliateAccrualConversionRepository {
	if s == nil || s.repo == nil {
		return nil
	}
	repo, _ := s.repo.(affiliateAccrualConversionRepository)
	return repo
}

// effectiveAffiliateRebateThreshold falls back to the default threshold when
// a rule value is missing or invalid (for example legacy rows or test stubs).
func effectiveAffiliateRebateThreshold(threshold float64) float64 {
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold <= 0 {
		return AffiliateRebateConversionDefaultThreshold
	}
	return threshold
}

// convertAffiliateRebateBase applies the configured percentage to the original
// accrual base and rounds half up to an integer amount in the system balance
// currency. Bases below the rule threshold are unchanged. A non-positive result
// is clamped to zero.
func convertAffiliateRebateBase(base, conversionPercent, threshold float64) float64 {
	threshold = effectiveAffiliateRebateThreshold(threshold)
	if base < threshold || base <= 0 {
		return base
	}
	converted := decimal.NewFromFloat(base).
		Mul(decimal.NewFromFloat(conversionPercent)).
		Div(decimal.NewFromInt(100)).
		Round(0).
		InexactFloat64()
	if converted <= 0 || math.IsNaN(converted) || math.IsInf(converted, 0) {
		return 0
	}
	return converted
}

// randomAffiliateRebateRoll returns a uniformly distributed value in [0, 100)
// with 0.01 resolution, matching the two-decimal probability input.
func randomAffiliateRebateRoll() float64 {
	n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(10000))
	if err != nil {
		return mathrand.Float64() * 100
	}
	return float64(n.Int64()) / 100
}

func (s *AffiliateService) rollAffiliateRebateConversion() float64 {
	if s != nil && s.rebateConversionRoll != nil {
		return s.rebateConversionRoll()
	}
	return randomAffiliateRebateRoll()
}

// maybeConvertAffiliateRebateBase checks the inviter's enabled conversion rule
// and, when the base reaches the rule's threshold and the per-event lottery
// hits, returns the converted base plus the immutable metadata for the
// conversion log.
func (s *AffiliateService) maybeConvertAffiliateRebateBase(
	ctx context.Context,
	inviterUserID int64,
	inviteeUserID int64,
	baseAmount float64,
	rebateRatePercent float64,
	source AffiliateRebateSource,
) (float64, *AffiliateRebateConversionSnapshot, error) {
	if inviterUserID <= 0 || baseAmount <= 0 {
		return baseAmount, nil, nil
	}
	repo := s.conversionRepository()
	if repo == nil {
		return baseAmount, nil, nil
	}
	rule, err := repo.GetEnabledRebateConversionRule(ctx, inviterUserID)
	if err != nil {
		return baseAmount, nil, err
	}
	if rule == nil || !rule.Enabled {
		return baseAmount, nil, nil
	}
	threshold := effectiveAffiliateRebateThreshold(rule.ThresholdAmount)
	if baseAmount < threshold {
		return baseAmount, nil, nil
	}
	probability := rule.ProbabilityPercent
	if math.IsNaN(probability) || math.IsInf(probability, 0) || probability <= AffiliateRebateConversionProbabilityMin {
		return baseAmount, nil, nil
	}
	if probability < AffiliateRebateConversionProbabilityMax {
		if roll := s.rollAffiliateRebateConversion(); roll >= probability {
			return baseAmount, nil, nil
		}
	}
	converted := convertAffiliateRebateBase(baseAmount, rule.ConversionPercent, threshold)
	if converted <= 0 {
		return 0, nil, nil
	}
	return converted, &AffiliateRebateConversionSnapshot{
		InviterUserID:       inviterUserID,
		InviteeUserID:       inviteeUserID,
		OriginalBaseAmount:  baseAmount,
		ConvertedBaseAmount: converted,
		ConversionPercent:   rule.ConversionPercent,
		ProbabilityPercent:  probability,
		RebateRatePercent:   rebateRatePercent,
		Source:              source,
	}, nil
}
