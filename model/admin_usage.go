package model

import (
	"github.com/0uiYu/api-project/common"
)

type AdminUsageSummary struct {
	TotalTokens           int64    `json:"total_tokens"`
	PurchaseCount         int64    `json:"purchase_count"`
	PurchaseUSD           *float64 `json:"purchase_usd"`
	GrossProfitUSD        *float64 `json:"gross_profit_usd"`
	GrossMargin           *float64 `json:"gross_margin"`
	TotalUserQuota        int64    `json:"total_user_quota"`
	TotalUsedQuota        int64    `json:"total_used_quota"`
	TotalUsers            int64    `json:"total_users"`
	UsersWithBalance      int64    `json:"users_with_balance"`
	TopUpAmount           float64  `json:"top_up_amount"`
	TodayTopUpAmount      float64  `json:"today_top_up_amount"`
	TodayNewUsers         int64    `json:"today_new_users"`
	Requests              int64    `json:"requests"`
	SuccessfulRequests    int64    `json:"successful_requests"`
	FailedRequests        int64    `json:"failed_requests"`
	InputTokens           int64    `json:"input_tokens"`
	OutputTokens          int64    `json:"output_tokens"`
	CacheReadTokens       int64    `json:"cache_read_tokens"`
	CacheWriteTokens      int64    `json:"cache_write_tokens"`
	ChargedQuota          int64    `json:"charged_quota"`
	ReferenceCostUSD      float64  `json:"reference_cost_usd"`
	ReferenceProfitUSD    float64  `json:"reference_profit_usd"`
	CostAvailableRequests int64    `json:"cost_available_requests"`
	Users                 int64    `json:"users"`
	Channels              int64    `json:"channels"`
	RequestsPerMinute     float64  `json:"requests_per_minute"`
	TokensPerMinute       float64  `json:"tokens_per_minute"`
	AverageLatencySeconds float64  `json:"average_latency_seconds"`
}

func GetAdminUsageSummary(startTime, endTime int64) (*AdminUsageSummary, error) {
	result := &AdminUsageSummary{}
	if err := DB.Model(&User{}).Select("COALESCE(SUM(quota), 0)").Scan(&result.TotalUserQuota).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&User{}).Select("COALESCE(SUM(used_quota), 0)").Scan(&result.TotalUsedQuota).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&User{}).Count(&result.TotalUsers).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&User{}).Where("quota > 0").Count(&result.UsersWithBalance).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&TopUp{}).Where("status = ? AND complete_time >= ? AND complete_time <= ?", common.TopUpStatusSuccess, startTime, endTime).Select("COALESCE(SUM(money), 0)").Scan(&result.TopUpAmount).Error; err != nil {
		return nil, err
	}
	todayStart := endTime - 24*3600
	if err := DB.Model(&TopUp{}).Where("status = ? AND complete_time >= ? AND complete_time <= ?", common.TopUpStatusSuccess, todayStart, endTime).Select("COALESCE(SUM(money), 0)").Scan(&result.TodayTopUpAmount).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&User{}).Where("created_at >= ? AND created_at <= ?", todayStart, endTime).Count(&result.TodayNewUsers).Error; err != nil {
		return nil, err
	}
	consumeQuery := LOG_DB.Model(&Log{}).
		Where("type = ? AND created_at >= ? AND created_at <= ?", LogTypeConsume, startTime, endTime)
	errorQuery := LOG_DB.Model(&Log{}).
		Where("type = ? AND created_at >= ? AND created_at <= ?", LogTypeError, startTime, endTime)
	var totals struct {
		Requests, InputTokens, OutputTokens, CacheReadTokens, CacheWriteTokens, ChargedQuota int64
		Users, Channels, Covered, ReferenceCount                                             int64
		Purchase, ReferenceCost, ReferenceProfit, Latency                                    float64
	}
	// Read charge, cost and usage from the same snapshot even during active traffic.
	if err := consumeQuery.Select(`
 COUNT(*) AS requests,
 COALESCE(SUM(` + logInputSQL + `),0) AS input_tokens,
 COALESCE(SUM(` + logOutputSQL + `),0) AS output_tokens,
 COALESCE(SUM(cache_read_tokens),0) AS cache_read_tokens,
 COALESCE(SUM(cache_write_tokens),0) AS cache_write_tokens,
 COALESCE(SUM(quota),0) AS charged_quota,
 COUNT(DISTINCT user_id) AS users,
 COUNT(DISTINCT CASE WHEN channel_id > 0 THEN channel_id END) AS channels,
 COUNT(purchase_usd) AS covered, COALESCE(SUM(purchase_usd),0) AS purchase,
 COUNT(CASE WHEN cost_available THEN 1 END) AS reference_count,
 COALESCE(SUM(CASE WHEN cost_available THEN reference_cost_usd ELSE 0 END),0) AS reference_cost,
 COALESCE(SUM(CASE WHEN cost_available THEN reference_profit_usd ELSE 0 END),0) AS reference_profit,
 COALESCE(AVG(use_time),0) AS latency`).Scan(&totals).Error; err != nil {
		return nil, err
	}
	if err := errorQuery.Count(&result.FailedRequests).Error; err != nil {
		return nil, err
	}
	result.SuccessfulRequests = totals.Requests
	result.Requests = totals.Requests + result.FailedRequests
	result.InputTokens, result.OutputTokens = totals.InputTokens, totals.OutputTokens
	result.CacheReadTokens, result.CacheWriteTokens = totals.CacheReadTokens, totals.CacheWriteTokens
	result.Users, result.Channels = totals.Users, totals.Channels
	result.ChargedQuota, result.AverageLatencySeconds = totals.ChargedQuota, totals.Latency
	result.CostAvailableRequests = totals.ReferenceCount
	result.ReferenceCostUSD, result.ReferenceProfitUSD = totals.ReferenceCost, totals.ReferenceProfit
	result.setPurchase(totals.Covered, totals.Purchase)
	windowMinutes := max(1.0, float64(endTime-startTime)/60)
	result.TotalTokens = result.InputTokens + result.OutputTokens
	result.RequestsPerMinute = float64(result.Requests) / windowMinutes
	result.TokensPerMinute = float64(result.TotalTokens) / windowMinutes
	return result, nil
}

func (s *AdminUsageSummary) setPurchase(covered int64, amount float64) {
	s.PurchaseCount = covered
	if covered == 0 || covered != s.SuccessfulRequests || common.QuotaPerUnit <= 0 {
		return
	}
	s.PurchaseUSD = &amount
	revenue := float64(s.ChargedQuota) / common.QuotaPerUnit
	profit := revenue - amount
	s.GrossProfitUSD = &profit
	if revenue > 0 {
		margin := profit / revenue
		s.GrossMargin = &margin
	}
}
