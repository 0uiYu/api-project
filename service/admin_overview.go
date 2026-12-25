package service

import (
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/0uiYu/api-project/setting/operation_setting"
)

const (
	adminOverviewLiveCacheTTL    = 2 * time.Second
	adminOverviewSummaryCacheTTL = 15 * time.Second
	adminOverviewLiveCacheKey    = "live"
	adminOverviewTopModelLimit   = 4
	adminOverviewChannelLimit    = 4
	adminOverviewChannelGoodRate = 99.0
)

var adminOverviewNow = time.Now

type AdminOverviewToday struct {
	NewUsers         int64   `json:"new_users"`
	NewUsersDeltaPct float64 `json:"new_users_delta_pct"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	TokensDeltaPct   float64 `json:"tokens_delta_pct"`
	RevenueUSD       float64 `json:"revenue_usd"`
	RevenueDeltaPct  float64 `json:"revenue_delta_pct"`
	ConsumedUSD      float64 `json:"consumed_usd"`
	ProfitUSD        float64 `json:"profit_usd"`
	ProfitDeltaPct   float64 `json:"profit_delta_pct"`
	ProfitMarginPct  float64 `json:"profit_margin_pct"`
	Orders           int64   `json:"orders"`
}

type AdminOverviewLiveResponse struct {
	Today     AdminOverviewToday `json:"today"`
	UpdatedAt int64              `json:"updated_at"`
}

type AdminOverviewTokens struct {
	Input    int64   `json:"input"`
	Output   int64   `json:"output"`
	Total    int64   `json:"total"`
	DeltaPct float64 `json:"delta_pct"`
}

type AdminOverviewTotals struct {
	UsersTotal      int64               `json:"users_total"`
	UsersDeltaPct   float64             `json:"users_delta_pct"`
	Tokens          AdminOverviewTokens `json:"tokens"`
	RevenueUSD      float64             `json:"revenue_usd"`
	RevenueDeltaPct float64             `json:"revenue_delta_pct"`
	ConsumedUSD     float64             `json:"consumed_usd"`
	ProfitUSD       float64             `json:"profit_usd"`
	ProfitDeltaPct  float64             `json:"profit_delta_pct"`
	ProfitMarginPct float64             `json:"profit_margin_pct"`
	Orders          int64               `json:"orders"`
}

type AdminOverviewMoneyTrend struct {
	RevenueUSD  []float64 `json:"revenue_usd"`
	ConsumedUSD []float64 `json:"consumed_usd"`
}

type AdminOverviewTokenTrend struct {
	Input  []int64 `json:"input"`
	Output []int64 `json:"output"`
}

type AdminOverviewUserTrend struct {
	NewUsers []int64 `json:"new_users"`
}

type AdminOverviewTrend struct {
	Dates []string                `json:"dates"`
	Money AdminOverviewMoneyTrend `json:"money"`
	Token AdminOverviewTokenTrend `json:"token"`
	User  AdminOverviewUserTrend  `json:"user"`
}

type AdminOverviewTopModel struct {
	Model    string  `json:"model"`
	IsOther  bool    `json:"is_other"`
	Tokens   int64   `json:"tokens"`
	CostUSD  float64 `json:"cost_usd"`
	SharePct float64 `json:"share_pct"`
}

type AdminOverviewNewUsers7d struct {
	Dates  []string `json:"dates"`
	Values []int64  `json:"values"`
}

type AdminOverviewChannelHealth struct {
	Id          int     `json:"id"`
	Name        string  `json:"name"`
	Calls       int64   `json:"calls"`
	SuccessRate float64 `json:"success_rate"`
	Status      string  `json:"status"`
}

type AdminOverviewSummaryResponse struct {
	Range         string                       `json:"range"`
	Totals        AdminOverviewTotals          `json:"totals"`
	Trend         AdminOverviewTrend           `json:"trend"`
	TopModels     []AdminOverviewTopModel      `json:"top_models"`
	NewUsers7d    AdminOverviewNewUsers7d      `json:"new_users_7d"`
	ChannelHealth []AdminOverviewChannelHealth `json:"channel_health"`
	UpdatedAt     int64                        `json:"updated_at"`
}

type adminOverviewCacheEntry[T any] struct {
	expiresAt time.Time
	data      T
}

var (
	adminOverviewCacheMu      sync.Mutex
	adminOverviewLiveCache    adminOverviewCacheEntry[AdminOverviewLiveResponse]
	adminOverviewLiveSet      bool
	adminOverviewSummaryCache = map[string]adminOverviewCacheEntry[AdminOverviewSummaryResponse]{}
)

func resetAdminOverviewCaches() {
	adminOverviewCacheMu.Lock()
	defer adminOverviewCacheMu.Unlock()
	adminOverviewLiveSet = false
	adminOverviewSummaryCache = map[string]adminOverviewCacheEntry[AdminOverviewSummaryResponse]{}
}

func adminOverviewCurrencyRate() float64 {
	rate := operation_setting.GetUsdToCurrencyRate(operation_setting.USDExchangeRate)
	if rate <= 0 {
		return 1
	}
	return rate
}

func adminOverviewQuotaToUSD(quota float64) float64 {
	if common.QuotaPerUnit <= 0 {
		return 0
	}
	return quota / common.QuotaPerUnit
}

func adminOverviewMoneyToUSD(money float64) float64 {
	return money / adminOverviewCurrencyRate()
}

func adminOverviewRound2(value float64) float64 {
	return math.Round(value*100) / 100
}

func adminOverviewPercentChange(current, previous float64) float64 {
	if previous == 0 {
		if current == 0 {
			return 0
		}
		return 100
	}
	return math.Round(((current-previous)/previous)*1000) / 10
}

func adminOverviewMarginPct(profit, revenue float64) float64 {
	if revenue <= 0 {
		return 0
	}
	return math.Round((profit/revenue)*1000) / 10
}

func adminOverviewDayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func adminOverviewLogValues(agg model.AdminOverviewLogAggregate) (input, output, total int64, quota float64) {
	input = int64(math.Round(agg.PromptTokens))
	output = int64(math.Round(agg.CompletionTokens))
	total = input + output
	return input, output, total, agg.Quota
}

func GetAdminOverviewLive() (AdminOverviewLiveResponse, error) {
	now := adminOverviewNow()
	adminOverviewCacheMu.Lock()
	if adminOverviewLiveSet && now.Before(adminOverviewLiveCache.expiresAt) {
		data := adminOverviewLiveCache.data
		adminOverviewCacheMu.Unlock()
		return data, nil
	}
	adminOverviewCacheMu.Unlock()

	resp, err := loadAdminOverviewLive(now)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	adminOverviewCacheMu.Lock()
	adminOverviewLiveCache = adminOverviewCacheEntry[AdminOverviewLiveResponse]{
		expiresAt: now.Add(adminOverviewLiveCacheTTL),
		data:      resp,
	}
	adminOverviewLiveSet = true
	adminOverviewCacheMu.Unlock()
	return resp, nil
}

func loadAdminOverviewLive(now time.Time) (AdminOverviewLiveResponse, error) {
	todayStart := adminOverviewDayStart(now)
	todayEnd := todayStart.AddDate(0, 0, 1).Unix()
	yesterdayStart := todayStart.AddDate(0, 0, -1).Unix()
	todayStartUnix := todayStart.Unix()

	todayLogs, err := model.SumAdminOverviewLogs(todayStartUnix, todayEnd)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	yesterdayLogs, err := model.SumAdminOverviewLogs(yesterdayStart, todayStartUnix)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	todayUsers, err := model.CountUsersBetween(todayStartUnix, todayEnd)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	yesterdayUsers, err := model.CountUsersBetween(yesterdayStart, todayStartUnix)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	todayTopUps, err := model.SumAdminOverviewTopUps(todayStartUnix, todayEnd)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}
	yesterdayTopUps, err := model.SumAdminOverviewTopUps(yesterdayStart, todayStartUnix)
	if err != nil {
		return AdminOverviewLiveResponse{}, err
	}

	todayInput, todayOutput, todayTotal, todayQuota := adminOverviewLogValues(todayLogs)
	_, _, yesterdayTotal, yesterdayQuota := adminOverviewLogValues(yesterdayLogs)
	todayRevenueUSD := adminOverviewMoneyToUSD(todayTopUps.Money)
	yesterdayRevenueUSD := adminOverviewMoneyToUSD(yesterdayTopUps.Money)
	todayConsumedUSD := adminOverviewQuotaToUSD(todayQuota)
	yesterdayConsumedUSD := adminOverviewQuotaToUSD(yesterdayQuota)
	todayProfitUSD := todayRevenueUSD - todayConsumedUSD
	yesterdayProfitUSD := yesterdayRevenueUSD - yesterdayConsumedUSD

	return AdminOverviewLiveResponse{
		Today: AdminOverviewToday{
			NewUsers:         todayUsers,
			NewUsersDeltaPct: adminOverviewPercentChange(float64(todayUsers), float64(yesterdayUsers)),
			InputTokens:      todayInput,
			OutputTokens:     todayOutput,
			TotalTokens:      todayTotal,
			TokensDeltaPct:   adminOverviewPercentChange(float64(todayTotal), float64(yesterdayTotal)),
			RevenueUSD:       adminOverviewRound2(todayRevenueUSD),
			RevenueDeltaPct:  adminOverviewPercentChange(todayRevenueUSD, yesterdayRevenueUSD),
			ConsumedUSD:      adminOverviewRound2(todayConsumedUSD),
			ProfitUSD:        adminOverviewRound2(todayProfitUSD),
			ProfitDeltaPct:   adminOverviewPercentChange(todayProfitUSD, yesterdayProfitUSD),
			ProfitMarginPct:  adminOverviewMarginPct(todayProfitUSD, todayRevenueUSD),
			Orders:           todayTopUps.Orders,
		},
		UpdatedAt: now.Unix(),
	}, nil
}

func GetAdminOverviewSummary(rangeKey string) (AdminOverviewSummaryResponse, error) {
	days := 7
	if rangeKey == "30d" {
		days = 30
	} else {
		rangeKey = "7d"
	}
	now := adminOverviewNow()
	adminOverviewCacheMu.Lock()
	if entry, ok := adminOverviewSummaryCache[rangeKey]; ok && now.Before(entry.expiresAt) {
		data := entry.data
		adminOverviewCacheMu.Unlock()
		return data, nil
	}
	adminOverviewCacheMu.Unlock()

	resp, err := loadAdminOverviewSummary(rangeKey, days, now)
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	adminOverviewCacheMu.Lock()
	adminOverviewSummaryCache[rangeKey] = adminOverviewCacheEntry[AdminOverviewSummaryResponse]{
		expiresAt: now.Add(adminOverviewSummaryCacheTTL),
		data:      resp,
	}
	adminOverviewCacheMu.Unlock()
	return resp, nil
}

func loadAdminOverviewSummary(rangeKey string, days int, now time.Time) (AdminOverviewSummaryResponse, error) {
	todayStart := adminOverviewDayStart(now)
	todayEnd := todayStart.AddDate(0, 0, 1)
	rangeStart := todayStart.AddDate(0, 0, -(days - 1))
	rangeEnd := todayEnd
	prevStart := rangeStart.AddDate(0, 0, -days)
	prevEnd := rangeStart

	dayStarts := make([]int64, days)
	dayEnds := make([]int64, days)
	dates := make([]string, days)
	for i := range days {
		start := rangeStart.AddDate(0, 0, i)
		dayStarts[i] = start.Unix()
		dayEnds[i] = start.AddDate(0, 0, 1).Unix()
		dates[i] = start.Format("2006-01-02")
	}

	revenueDaily := make([]float64, days)
	consumedDaily := make([]float64, days)
	inputDaily := make([]int64, days)
	outputDaily := make([]int64, days)
	userDaily := make([]int64, days)

	var totalInput, totalOutput int64
	var totalQuota float64
	var totalRevenueUSD, totalConsumedUSD float64

	for i := range days {
		logs, err := model.SumAdminOverviewLogs(dayStarts[i], dayEnds[i])
		if err != nil {
			return AdminOverviewSummaryResponse{}, err
		}
		input, output, _, quota := adminOverviewLogValues(logs)
		inputDaily[i] = input
		outputDaily[i] = output
		consumedDaily[i] = adminOverviewRound2(adminOverviewQuotaToUSD(quota))
		totalInput += input
		totalOutput += output
		totalQuota += quota
		totalConsumedUSD += adminOverviewQuotaToUSD(quota)
	}

	topUps, err := model.GetAdminOverviewTopUpsBetween(rangeStart.Unix(), rangeEnd.Unix())
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	for _, point := range topUps {
		idx := -1
		for i := range days {
			if point.CompleteTime >= dayStarts[i] && point.CompleteTime < dayEnds[i] {
				idx = i
				break
			}
		}
		if idx >= 0 {
			revenueDaily[idx] += adminOverviewMoneyToUSD(point.Money)
		}
	}
	for i := range days {
		revenueDaily[i] = adminOverviewRound2(revenueDaily[i])
	}
	totalTopUps, err := model.SumAdminOverviewTopUps(rangeStart.Unix(), rangeEnd.Unix())
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	totalRevenueUSD = adminOverviewMoneyToUSD(totalTopUps.Money)
	totalConsumedUSD = adminOverviewQuotaToUSD(totalQuota)

	usersTotal, err := model.CountUsersTotal()
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	userCreatedTimes, err := model.GetUserCreatedTimesBetween(rangeStart.Unix(), rangeEnd.Unix())
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	for _, ts := range userCreatedTimes {
		for i := range days {
			if ts >= dayStarts[i] && ts < dayEnds[i] {
				userDaily[i]++
				break
			}
		}
	}
	usersInRange := int64(len(userCreatedTimes))
	previousUsers := usersTotal - usersInRange
	usersDeltaPct := 0.0
	if previousUsers > 0 {
		usersDeltaPct = math.Round((float64(usersInRange)/float64(previousUsers))*1000) / 10
	}

	prevLogs, err := model.SumAdminOverviewLogs(prevStart.Unix(), prevEnd.Unix())
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	_, _, prevTotalTokens, prevQuota := adminOverviewLogValues(prevLogs)
	prevTopUps, err := model.SumAdminOverviewTopUps(prevStart.Unix(), prevEnd.Unix())
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}
	prevRevenueUSD := adminOverviewMoneyToUSD(prevTopUps.Money)
	prevConsumedUSD := adminOverviewQuotaToUSD(prevQuota)
	prevProfitUSD := prevRevenueUSD - prevConsumedUSD

	totalTokens := totalInput + totalOutput
	profitUSD := totalRevenueUSD - totalConsumedUSD

	topModels, err := loadAdminOverviewTopModels(rangeStart.Unix(), rangeEnd.Unix(), totalTokens)
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}

	last7Start := todayStart.AddDate(0, 0, -6)
	newUsers7dDates := make([]string, 7)
	newUsers7dValues := make([]int64, 7)
	for i := range 7 {
		day := last7Start.AddDate(0, 0, i)
		newUsers7dDates[i] = day.Format("2006-01-02")
	}
	if days == 7 {
		copy(newUsers7dValues, userDaily)
	} else {
		times7d, err := model.GetUserCreatedTimesBetween(last7Start.Unix(), todayEnd.Unix())
		if err != nil {
			return AdminOverviewSummaryResponse{}, err
		}
		for _, ts := range times7d {
			for i := range 7 {
				if ts >= last7Start.AddDate(0, 0, i).Unix() && ts < last7Start.AddDate(0, 0, i+1).Unix() {
					newUsers7dValues[i]++
					break
				}
			}
		}
	}

	channelHealth, err := loadAdminOverviewChannelHealth(now)
	if err != nil {
		return AdminOverviewSummaryResponse{}, err
	}

	return AdminOverviewSummaryResponse{
		Range: rangeKey,
		Totals: AdminOverviewTotals{
			UsersTotal:    usersTotal,
			UsersDeltaPct: usersDeltaPct,
			Tokens: AdminOverviewTokens{
				Input:    totalInput,
				Output:   totalOutput,
				Total:    totalTokens,
				DeltaPct: adminOverviewPercentChange(float64(totalTokens), float64(prevTotalTokens)),
			},
			RevenueUSD:      adminOverviewRound2(totalRevenueUSD),
			RevenueDeltaPct: adminOverviewPercentChange(totalRevenueUSD, prevRevenueUSD),
			ConsumedUSD:     adminOverviewRound2(totalConsumedUSD),
			ProfitUSD:       adminOverviewRound2(profitUSD),
			ProfitDeltaPct:  adminOverviewPercentChange(profitUSD, prevProfitUSD),
			ProfitMarginPct: adminOverviewMarginPct(profitUSD, totalRevenueUSD),
			Orders:          totalTopUps.Orders,
		},
		Trend: AdminOverviewTrend{
			Dates: dates,
			Money: AdminOverviewMoneyTrend{
				RevenueUSD:  revenueDaily,
				ConsumedUSD: consumedDaily,
			},
			Token: AdminOverviewTokenTrend{
				Input:  inputDaily,
				Output: outputDaily,
			},
			User: AdminOverviewUserTrend{
				NewUsers: userDaily,
			},
		},
		TopModels: topModels,
		NewUsers7d: AdminOverviewNewUsers7d{
			Dates:  newUsers7dDates,
			Values: newUsers7dValues,
		},
		ChannelHealth: channelHealth,
		UpdatedAt:     now.Unix(),
	}, nil
}

func loadAdminOverviewTopModels(start, end int64, totalTokens int64) ([]AdminOverviewTopModel, error) {
	rows, err := model.GetAdminOverviewModelUsage(start, end)
	if err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Tokens > rows[j].Tokens
	})
	result := make([]AdminOverviewTopModel, 0, adminOverviewTopModelLimit+1)
	var otherTokens float64
	var otherQuota float64
	for i, row := range rows {
		if i < adminOverviewTopModelLimit {
			share := 0.0
			if totalTokens > 0 {
				share = math.Round((row.Tokens/float64(totalTokens))*1000) / 10
			}
			result = append(result, AdminOverviewTopModel{
				Model:    row.ModelName,
				Tokens:   int64(math.Round(row.Tokens)),
				CostUSD:  adminOverviewRound2(adminOverviewQuotaToUSD(row.Quota)),
				SharePct: share,
			})
			continue
		}
		otherTokens += row.Tokens
		otherQuota += row.Quota
	}
	if otherTokens > 0 {
		share := 0.0
		if totalTokens > 0 {
			share = math.Round((otherTokens/float64(totalTokens))*1000) / 10
		}
		result = append(result, AdminOverviewTopModel{
			Model:    "",
			IsOther:  true,
			Tokens:   int64(math.Round(otherTokens)),
			CostUSD:  adminOverviewRound2(adminOverviewQuotaToUSD(otherQuota)),
			SharePct: share,
		})
	}
	return result, nil
}

func loadAdminOverviewChannelHealth(now time.Time) ([]AdminOverviewChannelHealth, error) {
	since := now.Add(-24 * time.Hour).Unix()
	until := now.Unix() + 1
	rows, err := model.GetAdminOverviewChannelUsage(since, until)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []AdminOverviewChannelHealth{}, nil
	}
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ChannelId)
	}
	names, err := model.GetChannelNamesByIds(ids)
	if err != nil {
		return nil, err
	}
	items := make([]AdminOverviewChannelHealth, 0, len(rows))
	for _, row := range rows {
		successes := row.Calls
		total := row.Calls + row.Failures
		if total <= 0 {
			continue
		}
		rate := math.Round((successes/total)*1000) / 10
		status := "warn"
		if rate >= adminOverviewChannelGoodRate {
			status = "good"
		}
		name := names[row.ChannelId]
		if name == "" {
			name = "#" + strconv.Itoa(row.ChannelId)
		}
		items = append(items, AdminOverviewChannelHealth{
			Id:          row.ChannelId,
			Name:        name,
			Calls:       int64(math.Round(total)),
			SuccessRate: rate,
			Status:      status,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Calls > items[j].Calls
	})
	if len(items) > adminOverviewChannelLimit {
		items = items[:adminOverviewChannelLimit]
	}
	return items, nil
}
