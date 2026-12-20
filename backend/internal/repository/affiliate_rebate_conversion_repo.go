package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func NewAffiliateRebateConversionRepository(client *dbent.Client) service.AffiliateRebateConversionRepository {
	return &affiliateRepository{client: client}
}

func resolveAffiliateRebateRatePercent(custom sql.NullFloat64, globalRaw string) float64 {
	if custom.Valid {
		return clampAffiliateRebateRateValue(custom.Float64)
	}
	if raw := strings.TrimSpace(globalRaw); raw != "" {
		if rate, err := strconv.ParseFloat(raw, 64); err == nil {
			return clampAffiliateRebateRateValue(rate)
		}
	}
	return service.AffiliateRebateRateDefault
}

func clampAffiliateRebateRateValue(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return service.AffiliateRebateRateDefault
	}
	if value < service.AffiliateRebateRateMin {
		return service.AffiliateRebateRateMin
	}
	if value > service.AffiliateRebateRateMax {
		return service.AffiliateRebateRateMax
	}
	return value
}

func (r *affiliateRepository) GetAffiliateRebateRatePercent(ctx context.Context, userID int64) (float64, error) {
	if userID <= 0 {
		return service.AffiliateRebateRateDefault, nil
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
SELECT ua.aff_rebate_rate_percent::double precision,
       COALESCE((SELECT s.value FROM settings s WHERE s.key = $2 LIMIT 1), '')
FROM users u
LEFT JOIN user_affiliates ua ON ua.user_id = u.id
WHERE u.id = $1
LIMIT 1`, userID, service.SettingKeyAffiliateRebateRate)
	if err != nil {
		return 0, fmt.Errorf("query affiliate rebate rate: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return service.AffiliateRebateRateDefault, nil
	}
	var custom sql.NullFloat64
	var globalRaw string
	if err := rows.Scan(&custom, &globalRaw); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return resolveAffiliateRebateRatePercent(custom, globalRaw), nil
}

func (r *affiliateRepository) GetEnabledRebateConversionRule(ctx context.Context, inviterUserID int64) (*service.AffiliateRebateConversionRule, error) {
	if inviterUserID <= 0 {
		return nil, nil
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
SELECT user_id,
       enabled,
       conversion_percent::double precision,
       probability_percent::double precision,
       threshold_amount::double precision,
       created_at,
       updated_at
FROM affiliate_rebate_conversion_rules
WHERE user_id = $1
  AND enabled = true`, inviterUserID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	var rule service.AffiliateRebateConversionRule
	if err := rows.Scan(
		&rule.UserID,
		&rule.Enabled,
		&rule.ConversionPercent,
		&rule.ProbabilityPercent,
		&rule.ThresholdAmount,
		&rule.CreatedAt,
		&rule.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &rule, rows.Err()
}

func (r *affiliateRepository) UserExists(ctx context.Context, userID int64) (bool, error) {
	if userID <= 0 {
		return false, nil
	}
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `SELECT 1 FROM users WHERE id = $1 LIMIT 1`, userID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return true, rows.Err()
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}

func (r *affiliateRepository) ListRebateConversionRules(ctx context.Context, filter service.AffiliateRebateConversionRuleFilter) ([]service.AffiliateRebateConversionRule, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	client := clientFromContext(ctx, r.client)
	from := `
FROM affiliate_rebate_conversion_rules r
JOIN users u ON u.id = r.user_id
LEFT JOIN user_affiliates ua ON ua.user_id = r.user_id
LEFT JOIN settings s ON s.key = 'affiliate_rebate_rate'`
	where := " WHERE 1=1"
	args := make([]any, 0, 4)
	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		where += fmt.Sprintf(" AND (LOWER(u.email) LIKE $%d OR LOWER(u.username) LIKE $%d OR r.user_id::text LIKE $%d)", len(args), len(args), len(args))
	}

	total, err := queryAffiliateRecordCount(ctx, client, "SELECT COUNT(*)"+from+where, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count affiliate rebate conversion rules: %w", err)
	}

	listArgs := append(append([]any{}, args...), filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := client.QueryContext(ctx, `
SELECT r.user_id,
       COALESCE(u.email, ''),
       COALESCE(u.username, ''),
       r.enabled,
       r.conversion_percent::double precision,
       r.probability_percent::double precision,
       r.threshold_amount::double precision,
       ua.aff_rebate_rate_percent::double precision,
       COALESCE(s.value, ''),
       r.created_at,
       r.updated_at`+from+where+`
ORDER BY r.updated_at DESC, r.user_id DESC
LIMIT $`+fmt.Sprint(len(listArgs)-1)+` OFFSET $`+fmt.Sprint(len(listArgs)), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list affiliate rebate conversion rules: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.AffiliateRebateConversionRule, 0)
	for rows.Next() {
		var item service.AffiliateRebateConversionRule
		var customRate sql.NullFloat64
		var globalRateRaw string
		if err := rows.Scan(
			&item.UserID,
			&item.Email,
			&item.Username,
			&item.Enabled,
			&item.ConversionPercent,
			&item.ProbabilityPercent,
			&item.ThresholdAmount,
			&customRate,
			&globalRateRaw,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.RebateRatePercent = resolveAffiliateRebateRatePercent(customRate, globalRateRaw)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *affiliateRepository) UpsertRebateConversionRule(ctx context.Context, userID int64, input service.AffiliateRebateConversionRuleInput, actorID int64) (*service.AffiliateRebateConversionRule, error) {
	client := clientFromContext(ctx, r.client)
	var actor any
	if actorID > 0 {
		actor = actorID
	}
	if _, err := client.ExecContext(ctx, `
INSERT INTO affiliate_rebate_conversion_rules (
    user_id,
    enabled,
    conversion_percent,
    probability_percent,
    threshold_amount,
    created_by,
    updated_by,
    created_at,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $6, NOW(), NOW())
ON CONFLICT (user_id) DO UPDATE SET
    enabled = EXCLUDED.enabled,
    conversion_percent = EXCLUDED.conversion_percent,
    probability_percent = EXCLUDED.probability_percent,
    threshold_amount = EXCLUDED.threshold_amount,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()`,
		userID,
		input.Enabled,
		input.ConversionPercent,
		input.ProbabilityPercent,
		input.ThresholdAmount,
		actor,
	); err != nil {
		return nil, fmt.Errorf("upsert affiliate rebate conversion rule: %w", err)
	}
	return r.getRebateConversionRuleByUserID(ctx, userID)
}

func (r *affiliateRepository) getRebateConversionRuleByUserID(ctx context.Context, userID int64) (*service.AffiliateRebateConversionRule, error) {
	client := clientFromContext(ctx, r.client)
	rows, err := client.QueryContext(ctx, `
SELECT r.user_id,
       COALESCE(u.email, ''),
       COALESCE(u.username, ''),
       r.enabled,
       r.conversion_percent::double precision,
       r.probability_percent::double precision,
       r.threshold_amount::double precision,
       ua.aff_rebate_rate_percent::double precision,
       COALESCE(s.value, ''),
       r.created_at,
       r.updated_at
FROM affiliate_rebate_conversion_rules r
JOIN users u ON u.id = r.user_id
LEFT JOIN user_affiliates ua ON ua.user_id = r.user_id
LEFT JOIN settings s ON s.key = 'affiliate_rebate_rate'
WHERE r.user_id = $1
LIMIT 1`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrAffiliateConversionRuleNotFound
	}
	var rule service.AffiliateRebateConversionRule
	var customRate sql.NullFloat64
	var globalRateRaw string
	if err := rows.Scan(
		&rule.UserID,
		&rule.Email,
		&rule.Username,
		&rule.Enabled,
		&rule.ConversionPercent,
		&rule.ProbabilityPercent,
		&rule.ThresholdAmount,
		&customRate,
		&globalRateRaw,
		&rule.CreatedAt,
		&rule.UpdatedAt,
	); err != nil {
		return nil, err
	}
	rule.RebateRatePercent = resolveAffiliateRebateRatePercent(customRate, globalRateRaw)
	return &rule, rows.Err()
}

func (r *affiliateRepository) DeleteRebateConversionRule(ctx context.Context, userID int64) (bool, error) {
	client := clientFromContext(ctx, r.client)
	res, err := client.ExecContext(ctx, `DELETE FROM affiliate_rebate_conversion_rules WHERE user_id = $1`, userID)
	if err != nil {
		return false, fmt.Errorf("delete affiliate rebate conversion rule: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *affiliateRepository) ListRebateConversionLogs(ctx context.Context, filter service.AffiliateRebateConversionLogFilter) ([]service.AffiliateRebateConversionLog, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	client := clientFromContext(ctx, r.client)
	from := `
FROM affiliate_rebate_conversion_logs l
JOIN users inviter ON inviter.id = l.inviter_user_id
LEFT JOIN users invitee ON invitee.id = l.invitee_user_id
WHERE 1=1`
	args := make([]any, 0, 8)
	if filter.InviterUserID != nil && *filter.InviterUserID > 0 {
		args = append(args, *filter.InviterUserID)
		from += fmt.Sprintf(" AND l.inviter_user_id = $%d", len(args))
	}
	if filter.SourceType != "" {
		args = append(args, filter.SourceType)
		from += fmt.Sprintf(" AND l.source_type = $%d", len(args))
	}
	if filter.StartAt != nil {
		args = append(args, *filter.StartAt)
		from += fmt.Sprintf(" AND l.created_at >= $%d", len(args))
	}
	if filter.EndAt != nil {
		args = append(args, *filter.EndAt)
		from += fmt.Sprintf(" AND l.created_at <= $%d", len(args))
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		n := len(args)
		from += fmt.Sprintf(" AND (LOWER(inviter.email) LIKE $%d OR LOWER(inviter.username) LIKE $%d OR LOWER(COALESCE(invitee.email, '')) LIKE $%d OR LOWER(COALESCE(invitee.username, '')) LIKE $%d OR l.ledger_id::text LIKE $%d OR COALESCE(l.source_order_id::text, '') LIKE $%d OR COALESCE(l.source_ref_id::text, '') LIKE $%d)", n, n, n, n, n, n, n)
	}

	total, err := queryAffiliateRecordCount(ctx, client, "SELECT COUNT(*)"+from, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count affiliate rebate conversion logs: %w", err)
	}

	orderColumn := "l.created_at"
	if column, ok := map[string]string{
		"created_at":            "l.created_at",
		"ledger_id":             "l.ledger_id",
		"rebate_amount":         "l.rebate_amount",
		"original_base_amount":  "l.original_base_amount",
		"converted_base_amount": "l.converted_base_amount",
	}[filter.SortBy]; ok {
		orderColumn = column
	}
	direction := "DESC"
	if !filter.SortDesc {
		direction = "ASC"
	}
	listArgs := append(append([]any{}, args...), filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := client.QueryContext(ctx, `
SELECT l.id,
       l.ledger_id,
       l.inviter_user_id,
       COALESCE(inviter.email, ''),
       COALESCE(inviter.username, ''),
       l.invitee_user_id,
       COALESCE(invitee.email, ''),
       COALESCE(invitee.username, ''),
       l.source_type,
       l.source_order_id,
       l.source_ref_id,
       l.original_base_amount::double precision,
       l.converted_base_amount::double precision,
       l.conversion_percent::double precision,
       l.probability_percent::double precision,
       l.rebate_rate_percent::double precision,
       l.rebate_amount::double precision,
       l.created_at`+from+`
ORDER BY `+orderColumn+` `+direction+`, l.id `+direction+`
LIMIT $`+fmt.Sprint(len(listArgs)-1)+` OFFSET $`+fmt.Sprint(len(listArgs)), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list affiliate rebate conversion logs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.AffiliateRebateConversionLog, 0)
	for rows.Next() {
		var item service.AffiliateRebateConversionLog
		var inviteeID sql.NullInt64
		var sourceOrderID sql.NullInt64
		var sourceRefID sql.NullInt64
		if err := rows.Scan(
			&item.ID,
			&item.LedgerID,
			&item.InviterUserID,
			&item.InviterEmail,
			&item.InviterUsername,
			&inviteeID,
			&item.InviteeEmail,
			&item.InviteeUsername,
			&item.SourceType,
			&sourceOrderID,
			&sourceRefID,
			&item.OriginalBaseAmount,
			&item.ConvertedBaseAmount,
			&item.ConversionPercent,
			&item.ProbabilityPercent,
			&item.RebateRatePercent,
			&item.RebateAmount,
			&item.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.InviteeUserID = nullableInt64Ptr(inviteeID)
		item.SourceOrderID = nullableInt64Ptr(sourceOrderID)
		item.SourceRefID = nullableInt64Ptr(sourceRefID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
