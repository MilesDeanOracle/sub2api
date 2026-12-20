package service

import (
	"context"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	// AffiliateRebateConversionDefaultThreshold is the default base amount
	// threshold in the system balance currency. Each rule may override it.
	AffiliateRebateConversionDefaultThreshold = 10.0
	// AffiliateRebateConversionThreshold kept as an alias for existing callers.
	AffiliateRebateConversionThreshold = AffiliateRebateConversionDefaultThreshold

	AffiliateRebateConversionMinPercent         = 0.0
	AffiliateRebateConversionMaxPercent         = 100.0
	AffiliateRebateConversionProbabilityMin     = 0.0
	AffiliateRebateConversionProbabilityMax     = 100.0
	AffiliateRebateConversionDefaultPercent     = 10.0
	AffiliateRebateConversionDefaultProbability = 100.0
	affiliateRebateConversionPercentMaxDecimals = 2
	affiliateRebateConversionDefaultPage        = 1
	affiliateRebateConversionDefaultPageSize    = 20
	affiliateRebateConversionMaxPageSize        = 100
)

const (
	AffiliateRebateSourcePaymentOrder = "payment_order"
	AffiliateRebateSourceRedeemCode   = "redeem_code"
	AffiliateRebateSourceAdminBalance = "admin_balance"
)

var (
	ErrAffiliateConversionRuleNotFound = infraerrors.NotFound("AFFILIATE_CONVERSION_RULE_NOT_FOUND", "affiliate rebate conversion rule not found")
	ErrAffiliateConversionNotFound     = infraerrors.NotFound("AFFILIATE_CONVERSION_NOT_FOUND", "affiliate rebate conversion service unavailable")
	ErrAffiliateConversionInvalid      = infraerrors.BadRequest("AFFILIATE_CONVERSION_INVALID", "invalid affiliate rebate conversion rule")
)

// AffiliateRebateConversionRule is one per-inviter conversion rule. UserID is
// the inviter whose invitees' accruals are converted.
type AffiliateRebateConversionRule struct {
	UserID             int64     `json:"user_id"`
	Email              string    `json:"email,omitempty"`
	Username           string    `json:"username,omitempty"`
	Enabled            bool      `json:"enabled"`
	ConversionPercent  float64   `json:"conversion_percent"`
	ProbabilityPercent float64   `json:"probability_percent"`
	ThresholdAmount    float64   `json:"threshold_amount"`
	RebateRatePercent  float64   `json:"rebate_rate_percent"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// AffiliateRebateConversionRuleInput is the admin update payload.
type AffiliateRebateConversionRuleInput struct {
	Enabled            bool    `json:"enabled"`
	ConversionPercent  float64 `json:"conversion_percent"`
	ProbabilityPercent float64 `json:"probability_percent"`
	ThresholdAmount    float64 `json:"threshold_amount"`
}

type AffiliateRebateConversionRuleFilter struct {
	Page     int
	PageSize int
	Search   string
}

type AffiliateRebateConversionLogFilter struct {
	Page          int
	PageSize      int
	Search        string
	InviterUserID *int64
	SourceType    string
	StartAt       *time.Time
	EndAt         *time.Time
	SortBy        string
	SortDesc      bool
}

// AffiliateRebateSource identifies where an accrual came from so conversion
// logs can distinguish payment orders, redeem codes and admin balance adds.
type AffiliateRebateSource struct {
	Type    string
	OrderID *int64
	RefID   *int64
}

// AffiliateRebateConversionSnapshot is the immutable conversion metadata
// written to affiliate_rebate_conversion_logs in the same transaction as the
// accrue ledger row.
type AffiliateRebateConversionSnapshot struct {
	InviterUserID       int64
	InviteeUserID       int64
	OriginalBaseAmount  float64
	ConvertedBaseAmount float64
	ConversionPercent   float64
	ProbabilityPercent  float64
	RebateRatePercent   float64
	Source              AffiliateRebateSource
}

// AffiliateRebateConversionLog is one admin-visible conversion log row joined
// with current user display fields.
type AffiliateRebateConversionLog struct {
	ID                  int64     `json:"id"`
	LedgerID            int64     `json:"ledger_id"`
	InviterUserID       int64     `json:"inviter_user_id"`
	InviterEmail        string    `json:"inviter_email"`
	InviterUsername     string    `json:"inviter_username"`
	InviteeUserID       *int64    `json:"invitee_user_id"`
	InviteeEmail        string    `json:"invitee_email"`
	InviteeUsername     string    `json:"invitee_username"`
	SourceType          string    `json:"source_type"`
	SourceOrderID       *int64    `json:"source_order_id"`
	SourceRefID         *int64    `json:"source_ref_id"`
	OriginalBaseAmount  float64   `json:"original_base_amount"`
	ConvertedBaseAmount float64   `json:"converted_base_amount"`
	ConversionPercent   float64   `json:"conversion_percent"`
	ProbabilityPercent  float64   `json:"probability_percent"`
	RebateRatePercent   float64   `json:"rebate_rate_percent"`
	RebateAmount        float64   `json:"rebate_amount"`
	CreatedAt           time.Time `json:"created_at"`
}

// AffiliateRebateConversionRepository is implemented by the main affiliate
// repository. Keeping it separate from AffiliateRepository preserves existing
// test stubs and keeps accrual conversion optional in unit tests.
type AffiliateRebateConversionRepository interface {
	GetEnabledRebateConversionRule(ctx context.Context, inviterUserID int64) (*AffiliateRebateConversionRule, error)
	AccrueQuotaWithConversion(ctx context.Context, inviterID, inviteeUserID int64, amount float64, freezeHours int, sourceOrderID *int64, conversion *AffiliateRebateConversionSnapshot) (bool, error)

	UserExists(ctx context.Context, userID int64) (bool, error)
	ListRebateConversionRules(ctx context.Context, filter AffiliateRebateConversionRuleFilter) ([]AffiliateRebateConversionRule, int64, error)
	UpsertRebateConversionRule(ctx context.Context, userID int64, input AffiliateRebateConversionRuleInput, actorID int64) (*AffiliateRebateConversionRule, error)
	DeleteRebateConversionRule(ctx context.Context, userID int64) (bool, error)
	ListRebateConversionLogs(ctx context.Context, filter AffiliateRebateConversionLogFilter) ([]AffiliateRebateConversionLog, int64, error)
}

// AffiliateRebateConversionService serves the operations console rule CRUD and
// conversion log queries.
type AffiliateRebateConversionService struct {
	repo             AffiliateRebateConversionRepository
	simulationAmount func() float64
	simulationRoll   func() float64
}

func NewAffiliateRebateConversionService(repo AffiliateRebateConversionRepository) *AffiliateRebateConversionService {
	return &AffiliateRebateConversionService{repo: repo}
}

func validateAffiliateRebateConversionRuleInput(input AffiliateRebateConversionRuleInput) error {
	if !isValidAffiliateConversionPercent(input.ConversionPercent) {
		return infraerrors.BadRequest("INVALID_CONVERSION_PERCENT", "Conversion percent must be between 0 and 100 with at most two decimal places")
	}
	if !isValidAffiliateConversionPercent(input.ProbabilityPercent) {
		return infraerrors.BadRequest("INVALID_PROBABILITY_PERCENT", "Probability percent must be between 0 and 100 with at most two decimal places")
	}
	if !isValidAffiliateConversionThreshold(input.ThresholdAmount) {
		return infraerrors.BadRequest("INVALID_THRESHOLD_AMOUNT", "Threshold amount must be greater than 0 with at most two decimal places")
	}
	return nil
}

func isValidAffiliateConversionThreshold(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return false
	}
	return math.Abs(v*100-math.Round(v*100)) <= 1e-6
}

func isValidAffiliateConversionPercent(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	if v < AffiliateRebateConversionMinPercent || v > AffiliateRebateConversionMaxPercent {
		return false
	}
	return math.Abs(v*100-math.Round(v*100)) <= 1e-6
}

func normalizeAffiliateRebateConversionRuleFilter(filter AffiliateRebateConversionRuleFilter) AffiliateRebateConversionRuleFilter {
	if filter.Page <= 0 {
		filter.Page = affiliateRebateConversionDefaultPage
	}
	if filter.PageSize <= 0 {
		filter.PageSize = affiliateRebateConversionDefaultPageSize
	}
	if filter.PageSize > affiliateRebateConversionMaxPageSize {
		filter.PageSize = affiliateRebateConversionMaxPageSize
	}
	filter.Search = strings.TrimSpace(filter.Search)
	return filter
}

func normalizeAffiliateRebateConversionLogFilter(filter AffiliateRebateConversionLogFilter) AffiliateRebateConversionLogFilter {
	if filter.Page <= 0 {
		filter.Page = affiliateRebateConversionDefaultPage
	}
	if filter.PageSize <= 0 {
		filter.PageSize = affiliateRebateConversionDefaultPageSize
	}
	if filter.PageSize > affiliateRebateConversionMaxPageSize {
		filter.PageSize = affiliateRebateConversionMaxPageSize
	}
	filter.Search = strings.TrimSpace(filter.Search)
	filter.SourceType = strings.TrimSpace(filter.SourceType)
	filter.SortBy = strings.TrimSpace(filter.SortBy)
	return filter
}

func (s *AffiliateRebateConversionService) ListRules(ctx context.Context, filter AffiliateRebateConversionRuleFilter) ([]AffiliateRebateConversionRule, int64, error) {
	if s == nil || s.repo == nil {
		return nil, 0, ErrAffiliateConversionNotFound
	}
	return s.repo.ListRebateConversionRules(ctx, normalizeAffiliateRebateConversionRuleFilter(filter))
}

func (s *AffiliateRebateConversionService) SaveRule(ctx context.Context, userID int64, input AffiliateRebateConversionRuleInput, actorID int64) (*AffiliateRebateConversionRule, error) {
	if userID <= 0 {
		return nil, infraerrors.BadRequest("INVALID_USER_ID", "Invalid user_id")
	}
	if s == nil || s.repo == nil {
		return nil, ErrAffiliateConversionNotFound
	}
	if err := validateAffiliateRebateConversionRuleInput(input); err != nil {
		return nil, err
	}
	exists, err := s.repo.UserExists(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrUserNotFound
	}
	return s.repo.UpsertRebateConversionRule(ctx, userID, input, actorID)
}

func (s *AffiliateRebateConversionService) DeleteRule(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return infraerrors.BadRequest("INVALID_USER_ID", "Invalid user_id")
	}
	if s == nil || s.repo == nil {
		return ErrAffiliateConversionNotFound
	}
	deleted, err := s.repo.DeleteRebateConversionRule(ctx, userID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrAffiliateConversionRuleNotFound
	}
	return nil
}

func (s *AffiliateRebateConversionService) ListLogs(ctx context.Context, filter AffiliateRebateConversionLogFilter) ([]AffiliateRebateConversionLog, int64, error) {
	if s == nil || s.repo == nil {
		return nil, 0, ErrAffiliateConversionNotFound
	}
	filter = normalizeAffiliateRebateConversionLogFilter(filter)
	if filter.SourceType != "" &&
		filter.SourceType != AffiliateRebateSourcePaymentOrder &&
		filter.SourceType != AffiliateRebateSourceRedeemCode &&
		filter.SourceType != AffiliateRebateSourceAdminBalance {
		return nil, 0, infraerrors.BadRequest("INVALID_SOURCE_TYPE", "Invalid source type")
	}
	return s.repo.ListRebateConversionLogs(ctx, filter)
}
