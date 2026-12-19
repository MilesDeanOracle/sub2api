package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"golang.org/x/sync/singleflight"
)

// TrendDataPoint represents a single point in trend data
type TrendDataPoint = usagestats.TrendDataPoint

// ModelStat represents usage statistics for a single model
type ModelStat = usagestats.ModelStat

// UserUsageTrendPoint represents user usage trend data point
type UserUsageTrendPoint = usagestats.UserUsageTrendPoint

// UserSpendingRankingItem represents a user spending ranking row.
type UserSpendingRankingItem = usagestats.UserSpendingRankingItem
type UserSpendingRankingResponse = usagestats.UserSpendingRankingResponse

// APIKeyUsageTrendPoint represents API key usage trend data point
type APIKeyUsageTrendPoint = usagestats.APIKeyUsageTrendPoint

// GetAPIKeyUsageTrend returns usage trend data grouped by API key and date
func (r *usageLogRepository) GetAPIKeyUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int) (results []APIKeyUsageTrendPoint, err error) {
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		WITH top_keys AS (
			SELECT api_key_id
			FROM usage_logs
			WHERE created_at >= $1 AND created_at < $2
			GROUP BY api_key_id
			ORDER BY SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) DESC
			LIMIT $3
		)
		SELECT
			TO_CHAR(u.created_at, '%s') as date,
			u.api_key_id,
			COALESCE(k.name, '') as key_name,
			COUNT(*) as requests,
			COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens
		FROM usage_logs u
		LEFT JOIN api_keys k ON u.api_key_id = k.id
		WHERE u.api_key_id IN (SELECT api_key_id FROM top_keys)
		  AND u.created_at >= $4 AND u.created_at < $5
		GROUP BY date, u.api_key_id, k.name
		ORDER BY date ASC, tokens DESC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]APIKeyUsageTrendPoint, 0)
	for rows.Next() {
		var row APIKeyUsageTrendPoint
		if err = rows.Scan(&row.Date, &row.APIKeyID, &row.KeyName, &row.Requests, &row.Tokens); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// GetUserUsageTrend returns usage trend data grouped by user and date
func (r *usageLogRepository) GetUserUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int, metric string) (results []UserUsageTrendPoint, err error) {
	dateFormat := safeDateFormat(granularity)
	rankExpr := "SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens)"
	if metric == "actual_cost" {
		rankExpr = "SUM(actual_cost)"
	}

	query := fmt.Sprintf(`
		WITH top_users AS (
			SELECT user_id
			FROM usage_logs
			WHERE created_at >= $1 AND created_at < $2
			GROUP BY user_id
			ORDER BY %s DESC, user_id ASC
			LIMIT $3
		)
		SELECT
			TO_CHAR(u.created_at, '%s') as date,
			u.user_id,
			COALESCE(us.email, '') as email,
			COALESCE(us.username, '') as username,
			COUNT(*) as requests,
			COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens,
			COALESCE(SUM(u.total_cost), 0) as cost,
			COALESCE(SUM(u.actual_cost), 0) as actual_cost
		FROM usage_logs u
		LEFT JOIN users us ON u.user_id = us.id
		WHERE u.user_id IN (SELECT user_id FROM top_users)
		  AND u.created_at >= $4 AND u.created_at < $5
		GROUP BY date, u.user_id, us.email, us.username
		ORDER BY date ASC, tokens DESC
	`, rankExpr, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]UserUsageTrendPoint, 0)
	for rows.Next() {
		var row UserUsageTrendPoint
		if err = rows.Scan(&row.Date, &row.UserID, &row.Email, &row.Username, &row.Requests, &row.Tokens, &row.Cost, &row.ActualCost); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// GetUserSpendingRanking returns user spending ranking aggregated within the time range.
func (r *usageLogRepository) GetUserSpendingRanking(ctx context.Context, startTime, endTime time.Time, limit int) (result *UserSpendingRankingResponse, err error) {
	if limit <= 0 {
		limit = 12
	}

	query := `
		WITH user_spend AS (
			SELECT
				u.user_id,
				COALESCE(us.email, '') as email,
				COALESCE(us.username, '') as username,
				COALESCE(SUM(u.actual_cost), 0) as actual_cost,
				COUNT(*) as requests,
				COALESCE(SUM(u.input_tokens + u.output_tokens + u.cache_creation_tokens + u.cache_read_tokens), 0) as tokens
			FROM usage_logs u
			LEFT JOIN users us ON u.user_id = us.id
			WHERE u.created_at >= $1 AND u.created_at < $2
			GROUP BY u.user_id, us.email, us.username
		),
		ranked AS (
			SELECT
				user_id,
				email,
				username,
				actual_cost,
				requests,
				tokens,
				COALESCE(SUM(actual_cost) OVER (), 0) as total_actual_cost,
				COALESCE(SUM(requests) OVER (), 0) as total_requests,
				COALESCE(SUM(tokens) OVER (), 0) as total_tokens
			FROM user_spend
			ORDER BY actual_cost DESC, tokens DESC, user_id ASC
			LIMIT $3
		)
		SELECT
			user_id,
			email,
			username,
			actual_cost,
			requests,
			tokens,
			total_actual_cost,
			total_requests,
			total_tokens
		FROM ranked
		ORDER BY actual_cost DESC, tokens DESC, user_id ASC
	`

	rows, err := r.sql.QueryContext(ctx, query, startTime, endTime, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			result = nil
		}
	}()

	ranking := make([]UserSpendingRankingItem, 0)
	totalActualCost := 0.0
	totalRequests := int64(0)
	totalTokens := int64(0)
	for rows.Next() {
		var row UserSpendingRankingItem
		if err = rows.Scan(&row.UserID, &row.Email, &row.Username, &row.ActualCost, &row.Requests, &row.Tokens, &totalActualCost, &totalRequests, &totalTokens); err != nil {
			return nil, err
		}
		ranking = append(ranking, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	return &UserSpendingRankingResponse{
		Ranking:         ranking,
		TotalActualCost: totalActualCost,
		TotalRequests:   totalRequests,
		TotalTokens:     totalTokens,
	}, nil
}

// GetUserUsageTrendByUserID 获取指定用户的使用趋势
func (r *usageLogRepository) GetUserUsageTrendByUserID(ctx context.Context, userID int64, startTime, endTime time.Time, granularity string) (results []TrendDataPoint, err error) {
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(created_at, '%s') as date,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			COALESCE(SUM(actual_cost), 0) as actual_cost
		FROM usage_logs
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY date
		ORDER BY date ASC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, userID, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanTrendRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetUserModelStats 获取指定用户的模型统计
func (r *usageLogRepository) GetUserModelStats(ctx context.Context, userID int64, startTime, endTime time.Time) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, 0, 0, 0, "", nil, nil, nil, usagestats.ModelSourceRequested, "", nil, nil)
}

// GetUsageTrendWithFilters returns usage trend data with optional filters
func (r *usageLogRepository) GetUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8) (results []TrendDataPoint, err error) {
	return r.getUsageTrendWithFilters(ctx, startTime, endTime, granularity, userID, apiKeyID, accountID, groupID, model, "", requestType, stream, billingType, "", nil, nil)
}

func (r *usageLogRepository) GetUsageTrendWithUsageFilters(ctx context.Context, startTime, endTime time.Time, granularity string, filters UsageLogFilters) (results []TrendDataPoint, err error) {
	return r.getUsageTrendWithFilters(ctx, startTime, endTime, granularity, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.ModelFilterSource, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2)
}

func (r *usageLogRepository) getUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, userID, apiKeyID, accountID, groupID int64, model string, modelSource string, requestType *int16, stream *bool, billingType *int8, billingMode string, upstreamModelMismatch *bool, nativeCompactionV2 *bool) (results []TrendDataPoint, err error) {
	if shouldUsePreaggregatedTrend(granularity, userID, apiKeyID, accountID, groupID, model, requestType, stream, billingType, billingMode, upstreamModelMismatch, nativeCompactionV2) {
		aggregated, aggregatedErr := r.getUsageTrendFromAggregates(ctx, startTime, endTime, granularity)
		if aggregatedErr == nil && len(aggregated) > 0 {
			return aggregated, nil
		}
	}

	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(created_at, '%s') as date,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			COALESCE(SUM(actual_cost), 0) as actual_cost
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, dateFormat)

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	query, args = appendUsageLogModelQueryFilter(query, args, model, modelSource)
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "")
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	if upstreamModelMismatch != nil {
		query += " AND " + upstreamModelMismatchCondition("upstream_model_mismatch", *upstreamModelMismatch)
	}
	query += " GROUP BY date ORDER BY date ASC"

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanTrendRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

func shouldUsePreaggregatedTrend(granularity string, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, billingMode string, upstreamModelMismatch *bool, nativeCompactionV2 *bool) bool {
	if granularity != "day" && granularity != "hour" {
		return false
	}
	return userID == 0 &&
		apiKeyID == 0 &&
		accountID == 0 &&
		groupID == 0 &&
		model == "" &&
		requestType == nil &&
		stream == nil &&
		billingType == nil &&
		billingMode == "" &&
		upstreamModelMismatch == nil &&
		nativeCompactionV2 == nil
}

func (r *usageLogRepository) getUsageTrendFromAggregates(ctx context.Context, startTime, endTime time.Time, granularity string) (results []TrendDataPoint, err error) {
	dateFormat := safeDateFormat(granularity)
	query := ""
	args := []any{startTime, endTime}

	switch granularity {
	case "hour":
		query = fmt.Sprintf(`
			SELECT
				TO_CHAR(bucket_start, '%s') as date,
				total_requests as requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) as total_tokens,
				total_cost as cost,
				actual_cost
			FROM usage_dashboard_hourly
			WHERE bucket_start >= $1 AND bucket_start < $2
			ORDER BY bucket_start ASC
		`, dateFormat)
	case "day":
		query = fmt.Sprintf(`
			SELECT
				TO_CHAR(bucket_date::timestamp, '%s') as date,
				total_requests as requests,
				input_tokens,
				output_tokens,
				cache_creation_tokens,
				cache_read_tokens,
				(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) as total_tokens,
				total_cost as cost,
				actual_cost
			FROM usage_dashboard_daily
			WHERE bucket_date >= $1::date AND bucket_date < $2::date
			ORDER BY bucket_date ASC
		`, dateFormat)
	default:
		return nil, nil
	}

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanTrendRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetModelStatsWithFilters returns model statistics with optional filters
func (r *usageLogRepository) GetModelStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, usagestats.ModelSourceRequested, "", nil, nil)
}

// GetModelStatsWithFiltersBySource returns model statistics with optional filters and model source dimension.
// source: requested | upstream | mapping.
func (r *usageLogRepository) GetModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8, source string) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, source, "", nil, nil)
}

func (r *usageLogRepository) GetModelStatsWithUsageFiltersBySource(ctx context.Context, startTime, endTime time.Time, filters UsageLogFilters, source string) (results []ModelStat, err error) {
	return r.getModelStatsWithFiltersBySource(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType, source, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2)
}

func (r *usageLogRepository) getModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, source string, billingMode string, upstreamModelMismatch *bool, nativeCompactionV2 *bool) (results []ModelStat, err error) {
	modelExpr := resolveModelDimensionExpression(source)

	query := fmt.Sprintf(`
		SELECT
			%s as model,
			COUNT(*) as requests,
			COALESCE(SUM(input_tokens), 0) as input_tokens,
			COALESCE(SUM(output_tokens), 0) as output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) as cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) as cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(total_cost), 0) as cost,
			COALESCE(SUM(actual_cost), 0) as actual_cost,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) as account_cost
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
	`, modelExpr)

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	if strings.TrimSpace(model) != "" {
		query += fmt.Sprintf(" AND %s = $%d", modelExpr, len(args)+1)
		args = append(args, model)
	}
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "")
	if billingType != nil {
		query += fmt.Sprintf(" AND billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "")
	if upstreamModelMismatch != nil {
		query += " AND " + upstreamModelMismatchCondition("upstream_model_mismatch", *upstreamModelMismatch)
	}
	query += fmt.Sprintf(" GROUP BY %s ORDER BY total_tokens DESC", modelExpr)

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		// 保持主错误优先；仅在无错误时回传 Close 失败。
		// 同时清空返回值，避免误用不完整结果。
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results, err = scanModelStatsRows(rows)
	if err != nil {
		return nil, err
	}
	return results, nil
}

// GetGroupStatsWithFilters returns group usage statistics with optional filters
func (r *usageLogRepository) GetGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) (results []usagestats.GroupStat, err error) {
	return r.getGroupStatsWithFilters(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, "", requestType, stream, billingType, "", nil, nil)
}

func (r *usageLogRepository) GetGroupStatsWithUsageFilters(ctx context.Context, startTime, endTime time.Time, filters UsageLogFilters) (results []usagestats.GroupStat, err error) {
	return r.getGroupStatsWithFilters(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType, filters.BillingMode, filters.UpstreamModelMismatch, filters.NativeCompactionV2)
}

func (r *usageLogRepository) getGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8, billingMode string, upstreamModelMismatch *bool, nativeCompactionV2 *bool) (results []usagestats.GroupStat, err error) {
	query := `
		SELECT
			COALESCE(ul.group_id, 0) as group_id,
			COALESCE(g.name, '') as group_name,
			COUNT(*) as requests,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(ul.total_cost), 0) as cost,
			COALESCE(SUM(ul.actual_cost), 0) as actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) as account_cost
		FROM usage_logs ul
		LEFT JOIN groups g ON g.id = ul.group_id
		WHERE ul.created_at >= $1 AND ul.created_at < $2
	`

	args := []any{startTime, endTime}
	if userID > 0 {
		query += fmt.Sprintf(" AND ul.user_id = $%d", len(args)+1)
		args = append(args, userID)
	}
	if apiKeyID > 0 {
		query += fmt.Sprintf(" AND ul.api_key_id = $%d", len(args)+1)
		args = append(args, apiKeyID)
	}
	if accountID > 0 {
		query += fmt.Sprintf(" AND ul.account_id = $%d", len(args)+1)
		args = append(args, accountID)
	}
	if groupID > 0 {
		query += fmt.Sprintf(" AND ul.group_id = $%d", len(args)+1)
		args = append(args, groupID)
	}
	if strings.TrimSpace(model) != "" {
		modelExpr := resolveModelDimensionExpressionWithAlias(usagestats.ModelSourceRequested, "ul")
		query += fmt.Sprintf(" AND %s = $%d", modelExpr, len(args)+1)
		args = append(args, model)
	}
	query, args = appendRequestTypeOrStreamQueryFilter(query, args, requestType, stream)
	query, args = appendNativeCompactionV2QueryFilter(query, args, nativeCompactionV2, "ul")
	if billingType != nil {
		query += fmt.Sprintf(" AND ul.billing_type = $%d", len(args)+1)
		args = append(args, int16(*billingType))
	}
	query, args = appendUsageLogBillingModeQueryFilter(query, args, billingMode, "ul")
	if upstreamModelMismatch != nil {
		query += " AND " + upstreamModelMismatchCondition("ul.upstream_model_mismatch", *upstreamModelMismatch)
	}
	query += " GROUP BY ul.group_id, g.name ORDER BY total_tokens DESC"

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]usagestats.GroupStat, 0)
	for rows.Next() {
		var row usagestats.GroupStat
		if err := rows.Scan(
			&row.GroupID,
			&row.GroupName,
			&row.Requests,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// GetUserBreakdownStats returns per-user usage breakdown within a specific dimension.
func (r *usageLogRepository) GetUserBreakdownStats(ctx context.Context, startTime, endTime time.Time, dim usagestats.UserBreakdownDimension, limit int) (results []usagestats.UserBreakdownItem, err error) {
	query := `
		SELECT
			COALESCE(ul.user_id, 0) as user_id,
			COALESCE(u.email, '') as email,
			COUNT(*) as requests,
			COALESCE(SUM(ul.input_tokens), 0) as input_tokens,
			COALESCE(SUM(ul.output_tokens), 0) as output_tokens,
			COALESCE(SUM(ul.cache_creation_tokens + ul.cache_read_tokens), 0) as cache_tokens,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) as total_tokens,
			COALESCE(SUM(ul.total_cost), 0) as cost,
			COALESCE(SUM(ul.actual_cost), 0) as actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) as account_cost
		FROM usage_logs ul
		LEFT JOIN users u ON u.id = ul.user_id
		WHERE ul.created_at >= $1 AND ul.created_at < $2
	`
	args := []any{startTime, endTime}

	if dim.GroupID > 0 {
		query += fmt.Sprintf(" AND ul.group_id = $%d", len(args)+1)
		args = append(args, dim.GroupID)
	}
	if dim.Model != "" {
		query += fmt.Sprintf(" AND %s = $%d", resolveModelDimensionExpression(dim.ModelType), len(args)+1)
		args = append(args, dim.Model)
	}
	if dim.Endpoint != "" {
		col := resolveEndpointColumn(dim.EndpointType)
		query += fmt.Sprintf(" AND %s = $%d", col, len(args)+1)
		args = append(args, dim.Endpoint)
	}
	if dim.UserID > 0 {
		query += fmt.Sprintf(" AND ul.user_id = $%d", len(args)+1)
		args = append(args, dim.UserID)
	}
	if dim.APIKeyID > 0 {
		query += fmt.Sprintf(" AND ul.api_key_id = $%d", len(args)+1)
		args = append(args, dim.APIKeyID)
	}
	if dim.AccountID > 0 {
		query += fmt.Sprintf(" AND ul.account_id = $%d", len(args)+1)
		args = append(args, dim.AccountID)
	}
	if dim.RequestType != nil {
		condition, conditionArgs := buildRequestTypeFilterConditionWithAlias(len(args)+1, *dim.RequestType, "ul")
		query += " AND " + condition
		args = append(args, conditionArgs...)
	}
	if dim.Stream != nil {
		query += fmt.Sprintf(" AND ul.stream = $%d", len(args)+1)
		args = append(args, *dim.Stream)
	}
	query, args = appendNativeCompactionV2QueryFilter(query, args, dim.NativeCompactionV2, "ul")
	if dim.BillingType != nil {
		query += fmt.Sprintf(" AND ul.billing_type = $%d", len(args)+1)
		args = append(args, *dim.BillingType)
	}

	// ORDER BY 列来自固定 allowlist(非用户原样字符串),避免 SQL 注入。
	orderBy := "actual_cost"
	switch dim.SortBy {
	case "total_tokens", "input_tokens", "output_tokens", "cache_tokens", "requests", "cost", "actual_cost":
		orderBy = dim.SortBy
	}
	query += " GROUP BY ul.user_id, u.email ORDER BY " + orderBy + " DESC"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]usagestats.UserBreakdownItem, 0)
	for rows.Next() {
		var row usagestats.UserBreakdownItem
		if err := rows.Scan(
			&row.UserID,
			&row.Email,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// groupUsageSummaryFlightTimeout 限定合并后共享查询的最长执行时间。
// 共享查询不随首个调用方的取消而中止，否则一个客户端断开会让其余等待者都拿到取消错误。
const groupUsageSummaryFlightTimeout = 2 * time.Minute

// doGroupUsageFlight 用 singleflight 合并相同 key 的并发查询：同一时刻只有一个调用真正访问数据库，
// 其余调用共享结果（包括错误）。它不缓存：查询返回后，下一次调用会重新查询，因此不会产生过期数据。
// 每个调用方拿到的都是结果切片的副本，避免调用方修改切片影响其他请求。
// 调用方自己的 ctx 取消时，只让自己提前返回，不影响共享查询。
func doGroupUsageFlight[T any](
	ctx context.Context,
	group *singleflight.Group,
	key string,
	load func(ctx context.Context) ([]T, error),
) ([]T, error) {
	ch := group.DoChan(key, func() (any, error) {
		flightCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), groupUsageSummaryFlightTimeout)
		defer cancel()
		return load(flightCtx)
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		rows, _ := res.Val.([]T)
		if rows == nil {
			return nil, nil
		}
		out := make([]T, len(rows))
		copy(out, rows)
		return out, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// GetAllGroupUsageSummary 返回所有分组在服务端配置时区内的今日、昨日与当前保留记录累计金额，
// 并叠加滚动窗口的缓存读写指标（供公开快照 / 管理端摘要展示）。
//
// token 指标与费用一样走“日汇总 + 小时汇总 + 尾段”，不再扫描 usage_logs 全表。
// 并发的相同查询（时间参数按秒截断后相同）会被合并为一次数据库查询。
func (r *usageLogRepository) GetAllGroupUsageSummary(ctx context.Context, todayStart, since24h, since7d time.Time) ([]usagestats.GroupUsageSummary, error) {
	key := fmt.Sprintf("all:%d:%d:%d", todayStart.Unix(), since24h.Unix(), since7d.Unix())
	return doGroupUsageFlight(ctx, &r.groupUsageFlight, key, func(ctx context.Context) ([]usagestats.GroupUsageSummary, error) {
		rows, err := r.queryGroupUsageSummaries(ctx, todayStart, since24h, since7d)
		if err != nil {
			return nil, err
		}
		results := make([]usagestats.GroupUsageSummary, 0, len(rows))
		for _, row := range rows {
			tokens := row.tokens
			results = append(results, usagestats.GroupUsageSummary{
				GroupID:                    row.groupID,
				TodayCost:                  row.todayCost,
				YesterdayCost:              row.yesterdayCost,
				TotalCost:                  row.totalCost,
				TodayInputTokens:           tokens.today.inputTokens,
				TodayCacheCreationTokens:   tokens.today.cacheCreationTokens,
				TodayCacheReadTokens:       tokens.today.cacheReadTokens,
				TodayCacheHitRate:          cacheHitRate(tokens.today.inputTokens, tokens.today.cacheCreationTokens, tokens.today.cacheReadTokens),
				Last24hInputTokens:         tokens.last24h.inputTokens,
				Last24hCacheCreationTokens: tokens.last24h.cacheCreationTokens,
				Last24hCacheReadTokens:     tokens.last24h.cacheReadTokens,
				Last24hCacheHitRate:        cacheHitRate(tokens.last24h.inputTokens, tokens.last24h.cacheCreationTokens, tokens.last24h.cacheReadTokens),
				Last7dInputTokens:          tokens.last7d.inputTokens,
				Last7dCacheCreationTokens:  tokens.last7d.cacheCreationTokens,
				Last7dCacheReadTokens:      tokens.last7d.cacheReadTokens,
				Last7dCacheHitRate:         cacheHitRate(tokens.last7d.inputTokens, tokens.last7d.cacheCreationTokens, tokens.last7d.cacheReadTokens),
				TotalInputTokens:           tokens.total.inputTokens,
				TotalCacheCreationTokens:   tokens.total.cacheCreationTokens,
				TotalCacheReadTokens:       tokens.total.cacheReadTokens,
				TotalCacheHitRate:          cacheHitRate(tokens.total.inputTokens, tokens.total.cacheCreationTokens, tokens.total.cacheReadTokens),
			})
		}
		return results, nil
	})
}

type groupCacheTokenWindow struct {
	inputTokens         int64
	cacheCreationTokens int64
	cacheReadTokens     int64
}

type groupCacheTokenTotals struct {
	today   groupCacheTokenWindow
	last24h groupCacheTokenWindow
	last7d  groupCacheTokenWindow
	total   groupCacheTokenWindow
}

// groupUsageSummaryRow 是一个分组的费用与 token 汇总。
type groupUsageSummaryRow struct {
	groupID       int64
	totalCost     float64
	todayCost     float64
	yesterdayCost float64
	tokens        groupCacheTokenTotals
}

// groupUsageEmptyTime 用来表示“空区间”：[epoch, epoch) 不会匹配任何记录。
var groupUsageEmptyTime = time.Unix(0, 0).UTC()

// groupTokenWindowPlan 描述一个滚动窗口（since 至今）里，位于尾段之前的那部分该从哪里读：
//   - [headFrom, headTo)：直接读 usage_logs（开头不足一小时的部分，或小时汇总覆盖不到时的整段）；
//   - [hourlyFrom, hourlyTo)：读小时汇总。
//
// 尾段（created_at >= tailStart）统一由尾段扫描负责，三者互不重叠。空区间用 [epoch, epoch) 表示。
type groupTokenWindowPlan struct {
	headFrom, headTo     time.Time
	hourlyFrom, hourlyTo time.Time
}

// planGroupTokenWindow 计算一个滚动窗口的读取区间。
//
//   - since >= tailStart：窗口完全落在尾段内，不读小时汇总也不读头部；
//   - 小时汇总能覆盖窗口起点后的整点（向上取整到整点 >= hourlyCoverFrom）：
//     头部只读 [since, 整点)，最多一小时的数据；中间读小时汇总 [整点, tailStart)；
//   - 否则（回填未完成、窗口超过小时汇总保留期、水位无效等）整段退回 usage_logs：[since, tailStart)。
func planGroupTokenWindow(since time.Time, state groupUsageRollupSnapshot) groupTokenWindowPlan {
	plan := groupTokenWindowPlan{
		headFrom: groupUsageEmptyTime, headTo: groupUsageEmptyTime,
		hourlyFrom: groupUsageEmptyTime, hourlyTo: groupUsageEmptyTime,
	}
	since = since.UTC()
	if !since.Before(state.tailStart) {
		return plan
	}
	if state.valid && state.hourlyUsable {
		boundary := service.GroupUsageCeilHour(since)
		if !boundary.Before(state.hourlyCoverFrom) {
			if boundary.After(state.tailStart) {
				boundary = state.tailStart
			}
			plan.headFrom, plan.headTo = since, boundary
			plan.hourlyFrom, plan.hourlyTo = boundary, state.tailStart
			return plan
		}
	}
	plan.headFrom, plan.headTo = since, state.tailStart
	return plan
}

// queryGroupUsageSummaries 读一次汇总水位，并用一条查询返回各分组的费用与 token 汇总。
//
//   - 累计     = 日汇总 [retainedDate, closedBefore) + 尾段 [tailStart, now)
//   - 今日     = 尾段中 created_at >= todayStart 的部分
//   - 24h / 7d = 头部（usage_logs，不足一小时的部分）+ 小时汇总（整点）+ 尾段中 created_at >= since 的部分
//
// 水位无效时历史日桶与小时汇总都不参与，尾段起点回到保留下界，等价于整段查 usage_logs。
// 费用和 token 共用同一次尾段扫描。保持 FROM groups LEFT JOIN 语义：没有用量的分组返回 0。
//
// 前提：usage_logs 的 token 列只在插入时写入，之后不再修改（写入 SQL 均为 ON CONFLICT DO NOTHING），
// 因此失效触发器无需监听 token 列。
func (r *usageLogRepository) queryGroupUsageSummaries(ctx context.Context, todayStart, since24h, since7d time.Time) (results []groupUsageSummaryRow, err error) {
	todayStart = service.GroupUsageTodayStart(todayStart)
	yesterdayStart := service.GroupUsageYesterdayStart(todayStart)
	timezoneName := service.GroupUsageTimezoneName()
	todayDate := service.GroupUsageDate(todayStart)
	yesterdayDate := service.GroupUsageDate(yesterdayStart)
	since24h = since24h.UTC()
	since7d = since7d.UTC()

	state, err := r.readGroupUsageRollupSnapshot(ctx, timezoneName, todayDate)
	if err != nil {
		return nil, err
	}
	window24h := planGroupTokenWindow(since24h, state)
	window7d := planGroupTokenWindow(since7d, state)

	// 所有时间边界（尾段起点、各区间端点）都必须以**查询参数**的形式给进来。
	//
	// 此前尾段起点是在同一条 SQL 里由 state CTE 算出、再 CROSS JOIN 给 tail 用的，
	// 于是 created_at 的下界对 planner 来说是个运行期才知道的值：既进不了
	// index cond，也估不准选择性，只能退化成 usage_logs 全表扫。
	// 生产实测（1721 万行 / PostgreSQL 17）：
	//   Seq Scan on usage_logs … rows=17212870, Rows Removed by Join Filter: 17178082
	//   Execution Time: 48720 ms
	// 换成参数之后走 idx_usage_logs_created_at：
	//   Index Scan … Index Cond: (created_at >= $7)
	//   Execution Time: 34 ms
	const query = `
		WITH historical AS (
			SELECT
				rollup.group_id,
				COALESCE(SUM(rollup.actual_cost), 0) AS actual_cost,
				COALESCE(SUM(rollup.actual_cost) FILTER (
					WHERE rollup.bucket_date = $3::date
				), 0) AS yesterday_cost,
				COALESCE(SUM(rollup.input_tokens), 0) AS input_tokens,
				COALESCE(SUM(rollup.cache_creation_tokens), 0) AS cache_creation_tokens,
				COALESCE(SUM(rollup.cache_read_tokens), 0) AS cache_read_tokens
			FROM usage_group_daily_rollups rollup
			WHERE $4::boolean
				AND rollup.bucket_date >= $5::date
				AND rollup.bucket_date < $6::date
			GROUP BY rollup.group_id
		),
		tail AS (
			SELECT
				ul.group_id,
				COALESCE(SUM(ul.actual_cost), 0) AS actual_cost,
				COALESCE(SUM(ul.actual_cost) FILTER (WHERE ul.created_at >= $1), 0) AS today_cost,
				COALESCE(SUM(ul.actual_cost) FILTER (
					WHERE ul.created_at >= $2
						AND ul.created_at < $1
				), 0) AS yesterday_cost,
				COALESCE(SUM(ul.input_tokens), 0) AS total_input_tokens,
				COALESCE(SUM(ul.cache_creation_tokens), 0) AS total_cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens), 0) AS total_cache_read_tokens,
				COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $1), 0) AS today_input_tokens,
				COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $1), 0) AS today_cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $1), 0) AS today_cache_read_tokens,
				COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $8), 0) AS last_24h_input_tokens,
				COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $8), 0) AS last_24h_cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $8), 0) AS last_24h_cache_read_tokens,
				COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $9), 0) AS last_7d_input_tokens,
				COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $9), 0) AS last_7d_cache_creation_tokens,
				COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $9), 0) AS last_7d_cache_read_tokens
			FROM usage_logs ul
			WHERE ul.created_at >= $7
			GROUP BY ul.group_id
		),
		hourly AS (
			SELECT
				hr.group_id,
				COALESCE(SUM(hr.input_tokens) FILTER (WHERE hr.bucket_start >= $10 AND hr.bucket_start < $11), 0) AS last_24h_input_tokens,
				COALESCE(SUM(hr.cache_creation_tokens) FILTER (WHERE hr.bucket_start >= $10 AND hr.bucket_start < $11), 0) AS last_24h_cache_creation_tokens,
				COALESCE(SUM(hr.cache_read_tokens) FILTER (WHERE hr.bucket_start >= $10 AND hr.bucket_start < $11), 0) AS last_24h_cache_read_tokens,
				COALESCE(SUM(hr.input_tokens) FILTER (WHERE hr.bucket_start >= $12 AND hr.bucket_start < $13), 0) AS last_7d_input_tokens,
				COALESCE(SUM(hr.cache_creation_tokens) FILTER (WHERE hr.bucket_start >= $12 AND hr.bucket_start < $13), 0) AS last_7d_cache_creation_tokens,
				COALESCE(SUM(hr.cache_read_tokens) FILTER (WHERE hr.bucket_start >= $12 AND hr.bucket_start < $13), 0) AS last_7d_cache_read_tokens
			FROM usage_group_hourly_token_rollups hr
			WHERE (hr.bucket_start >= $10 AND hr.bucket_start < $11)
				OR (hr.bucket_start >= $12 AND hr.bucket_start < $13)
			GROUP BY hr.group_id
		),
		head AS (
			SELECT
				hd.group_id,
				COALESCE(SUM(hd.input_tokens) FILTER (WHERE hd.created_at >= $14 AND hd.created_at < $15), 0) AS last_24h_input_tokens,
				COALESCE(SUM(hd.cache_creation_tokens) FILTER (WHERE hd.created_at >= $14 AND hd.created_at < $15), 0) AS last_24h_cache_creation_tokens,
				COALESCE(SUM(hd.cache_read_tokens) FILTER (WHERE hd.created_at >= $14 AND hd.created_at < $15), 0) AS last_24h_cache_read_tokens,
				COALESCE(SUM(hd.input_tokens) FILTER (WHERE hd.created_at >= $16 AND hd.created_at < $17), 0) AS last_7d_input_tokens,
				COALESCE(SUM(hd.cache_creation_tokens) FILTER (WHERE hd.created_at >= $16 AND hd.created_at < $17), 0) AS last_7d_cache_creation_tokens,
				COALESCE(SUM(hd.cache_read_tokens) FILTER (WHERE hd.created_at >= $16 AND hd.created_at < $17), 0) AS last_7d_cache_read_tokens
			FROM usage_logs hd
			WHERE (hd.created_at >= $14 AND hd.created_at < $15)
				OR (hd.created_at >= $16 AND hd.created_at < $17)
			GROUP BY hd.group_id
		)
		SELECT
			g.id AS group_id,
			COALESCE(historical.actual_cost, 0) + COALESCE(tail.actual_cost, 0) AS total_cost,
			COALESCE(tail.today_cost, 0) AS today_cost,
			COALESCE(historical.yesterday_cost, 0) + COALESCE(tail.yesterday_cost, 0) AS yesterday_cost,
			(COALESCE(historical.input_tokens, 0) + COALESCE(tail.total_input_tokens, 0))::bigint AS total_input_tokens,
			(COALESCE(historical.cache_creation_tokens, 0) + COALESCE(tail.total_cache_creation_tokens, 0))::bigint AS total_cache_creation_tokens,
			(COALESCE(historical.cache_read_tokens, 0) + COALESCE(tail.total_cache_read_tokens, 0))::bigint AS total_cache_read_tokens,
			COALESCE(tail.today_input_tokens, 0)::bigint AS today_input_tokens,
			COALESCE(tail.today_cache_creation_tokens, 0)::bigint AS today_cache_creation_tokens,
			COALESCE(tail.today_cache_read_tokens, 0)::bigint AS today_cache_read_tokens,
			(COALESCE(tail.last_24h_input_tokens, 0) + COALESCE(hourly.last_24h_input_tokens, 0) + COALESCE(head.last_24h_input_tokens, 0))::bigint AS last_24h_input_tokens,
			(COALESCE(tail.last_24h_cache_creation_tokens, 0) + COALESCE(hourly.last_24h_cache_creation_tokens, 0) + COALESCE(head.last_24h_cache_creation_tokens, 0))::bigint AS last_24h_cache_creation_tokens,
			(COALESCE(tail.last_24h_cache_read_tokens, 0) + COALESCE(hourly.last_24h_cache_read_tokens, 0) + COALESCE(head.last_24h_cache_read_tokens, 0))::bigint AS last_24h_cache_read_tokens,
			(COALESCE(tail.last_7d_input_tokens, 0) + COALESCE(hourly.last_7d_input_tokens, 0) + COALESCE(head.last_7d_input_tokens, 0))::bigint AS last_7d_input_tokens,
			(COALESCE(tail.last_7d_cache_creation_tokens, 0) + COALESCE(hourly.last_7d_cache_creation_tokens, 0) + COALESCE(head.last_7d_cache_creation_tokens, 0))::bigint AS last_7d_cache_creation_tokens,
			(COALESCE(tail.last_7d_cache_read_tokens, 0) + COALESCE(hourly.last_7d_cache_read_tokens, 0) + COALESCE(head.last_7d_cache_read_tokens, 0))::bigint AS last_7d_cache_read_tokens
		FROM groups g
		LEFT JOIN historical ON historical.group_id = g.id
		LEFT JOIN tail ON tail.group_id = g.id
		LEFT JOIN hourly ON hourly.group_id = g.id
		LEFT JOIN head ON head.group_id = g.id
		ORDER BY g.id
	`

	rows, err := r.sql.QueryContext(
		ctx,
		query,
		todayStart,
		yesterdayStart,
		yesterdayDate,
		state.valid,
		state.retainedDate,
		state.closedBefore,
		state.tailStart,
		since24h,
		since7d,
		window24h.hourlyFrom,
		window24h.hourlyTo,
		window7d.hourlyFrom,
		window7d.hourlyTo,
		window24h.headFrom,
		window24h.headTo,
		window7d.headFrom,
		window7d.headTo,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			results = nil
		}
	}()

	results = make([]groupUsageSummaryRow, 0)
	for rows.Next() {
		var row groupUsageSummaryRow
		if err := rows.Scan(
			&row.groupID,
			&row.totalCost,
			&row.todayCost,
			&row.yesterdayCost,
			&row.tokens.total.inputTokens,
			&row.tokens.total.cacheCreationTokens,
			&row.tokens.total.cacheReadTokens,
			&row.tokens.today.inputTokens,
			&row.tokens.today.cacheCreationTokens,
			&row.tokens.today.cacheReadTokens,
			&row.tokens.last24h.inputTokens,
			&row.tokens.last24h.cacheCreationTokens,
			&row.tokens.last24h.cacheReadTokens,
			&row.tokens.last7d.inputTokens,
			&row.tokens.last7d.cacheCreationTokens,
			&row.tokens.last7d.cacheReadTokens,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// GetGroupCacheUsageSummary returns rolling cache usage windows for every group.
//
// 与 GetAllGroupUsageSummary 共用同一套“日汇总 + 小时汇总 + 尾段”读取逻辑；
// 并发的相同查询（时间参数按秒截断后相同）会被合并为一次数据库查询。
func (r *usageLogRepository) GetGroupCacheUsageSummary(ctx context.Context, since24h, since7d time.Time) ([]usagestats.GroupCacheUsageSummary, error) {
	key := fmt.Sprintf("cache:%d:%d", since24h.Unix(), since7d.Unix())
	return doGroupUsageFlight(ctx, &r.groupUsageFlight, key, func(ctx context.Context) ([]usagestats.GroupCacheUsageSummary, error) {
		// 滚动窗口以“当前时刻”为终点：since24h 即 now-24h。今日起点只用于校验水位是否在未来。
		rows, err := r.queryGroupUsageSummaries(ctx, since24h.Add(24*time.Hour), since24h, since7d)
		if err != nil {
			return nil, err
		}
		var results []usagestats.GroupCacheUsageSummary
		for _, row := range rows {
			var item usagestats.GroupCacheUsageSummary
			item.GroupID = row.groupID
			item.Last24h = usagestats.GroupCacheUsageWindow{
				InputTokens:         row.tokens.last24h.inputTokens,
				CacheCreationTokens: row.tokens.last24h.cacheCreationTokens,
				CacheReadTokens:     row.tokens.last24h.cacheReadTokens,
			}
			item.Last7d = usagestats.GroupCacheUsageWindow{
				InputTokens:         row.tokens.last7d.inputTokens,
				CacheCreationTokens: row.tokens.last7d.cacheCreationTokens,
				CacheReadTokens:     row.tokens.last7d.cacheReadTokens,
			}
			item.Total = usagestats.GroupCacheUsageWindow{
				InputTokens:         row.tokens.total.inputTokens,
				CacheCreationTokens: row.tokens.total.cacheCreationTokens,
				CacheReadTokens:     row.tokens.total.cacheReadTokens,
			}
			item.Last24h.CacheHitRate = cacheHitRate(item.Last24h.InputTokens, item.Last24h.CacheCreationTokens, item.Last24h.CacheReadTokens)
			item.Last7d.CacheHitRate = cacheHitRate(item.Last7d.InputTokens, item.Last7d.CacheCreationTokens, item.Last7d.CacheReadTokens)
			item.Total.CacheHitRate = cacheHitRate(item.Total.InputTokens, item.Total.CacheCreationTokens, item.Total.CacheReadTokens)
			results = append(results, item)
		}
		return results, nil
	})
}

func cacheHitRate(inputTokens, cacheCreationTokens, cacheReadTokens int64) float64 {
	totalPromptTokens := inputTokens + cacheCreationTokens + cacheReadTokens
	if totalPromptTokens <= 0 || cacheReadTokens <= 0 {
		return 0
	}
	return float64(cacheReadTokens) / float64(totalPromptTokens) * 100
}

// resolveModelDimensionExpression maps model source type to a safe SQL expression.
func resolveModelDimensionExpression(modelType string) string {
	return resolveModelDimensionExpressionWithAlias(modelType, "")
}

func resolveModelDimensionExpressionWithAlias(modelType, alias string) string {
	column := func(name string) string {
		if alias == "" {
			return name
		}
		return alias + "." + name
	}
	requestedExpr := fmt.Sprintf("COALESCE(NULLIF(TRIM(%s), ''), %s)", column("requested_model"), column("model"))
	upstreamExpr := fmt.Sprintf("COALESCE(NULLIF(TRIM(%s), ''), %s)", column("upstream_model"), column("model"))
	switch usagestats.NormalizeModelSource(modelType) {
	case usagestats.ModelSourceUpstream:
		return upstreamExpr
	case usagestats.ModelSourceMapping:
		return fmt.Sprintf("(%s || ' -> ' || %s)", requestedExpr, upstreamExpr)
	default:
		return requestedExpr
	}
}

func scanTrendRows(rows *sql.Rows) ([]TrendDataPoint, error) {
	results := make([]TrendDataPoint, 0)
	for rows.Next() {
		var row TrendDataPoint
		if err := rows.Scan(
			&row.Date,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func scanModelStatsRows(rows *sql.Rows) ([]ModelStat, error) {
	results := make([]ModelStat, 0)
	for rows.Next() {
		var row ModelStat
		if err := rows.Scan(
			&row.Model,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}
