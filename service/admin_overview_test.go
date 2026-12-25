package service

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupAdminOverviewTest(t *testing.T, now time.Time) {
	t.Helper()
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousQuotaPerUnit := common.QuotaPerUnit
	previousNow := adminOverviewNow

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Log{}, &model.TopUp{}, &model.Channel{}))
	model.DB = db
	model.LOG_DB = db
	common.QuotaPerUnit = 500000
	adminOverviewNow = func() time.Time { return now }
	resetAdminOverviewCaches()

	t.Cleanup(func() {
		resetAdminOverviewCaches()
		adminOverviewNow = previousNow
		common.QuotaPerUnit = previousQuotaPerUnit
		model.DB, model.LOG_DB = previousDB, previousLogDB
		_ = sqlDB.Close()
	})
}

func seedOverviewUser(t *testing.T, name string, createdAt int64) {
	t.Helper()
	require.NoError(t, model.DB.Create(&model.User{
		Username:  name,
		Password:  "placeholder",
		AffCode:   "aff-" + name,
		CreatedAt: createdAt,
	}).Error)
}

func seedOverviewLog(t *testing.T, logType int, createdAt int64, modelName string, prompt, completion, quota, channelID int) {
	t.Helper()
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		CreatedAt:        createdAt,
		Type:             logType,
		ModelName:        modelName,
		PromptTokens:     prompt,
		CompletionTokens: completion,
		Quota:            quota,
		ChannelId:        channelID,
	}).Error)
}

func seedOverviewTopUp(t *testing.T, tradeNo, status string, money float64, completeTime int64) {
	t.Helper()
	require.NoError(t, model.DB.Create(&model.TopUp{
		UserId:       1,
		Amount:       1,
		Money:        money,
		TradeNo:      tradeNo,
		CreateTime:   completeTime,
		CompleteTime: completeTime,
		Status:       status,
	}).Error)
}

func TestAdminOverviewLiveAndSummary(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	setupAdminOverviewTest(t, now)
	todayStart := adminOverviewDayStart(now)
	day := func(offset int) int64 { return todayStart.AddDate(0, 0, offset).Unix() }
	hour := int64(3600)

	// Users: 2 ten days ago, 1 yesterday, 2 today.
	seedOverviewUser(t, "old-a", day(-10)+hour)
	seedOverviewUser(t, "old-b", day(-10)+2*hour)
	seedOverviewUser(t, "yesterday", day(-1)+hour)
	seedOverviewUser(t, "today-a", day(0)+hour)
	seedOverviewUser(t, "today-b", day(0)+11*hour)

	// Channels.
	require.NoError(t, model.DB.Create(&model.Channel{Id: 1, Name: "OpenAI 主渠道", Key: "k1"}).Error)
	require.NoError(t, model.DB.Create(&model.Channel{Id: 2, Name: "Claude 官方", Key: "k2"}).Error)

	// Today logs: 2 consume on 2 channels, 1 error on channel 1.
	seedOverviewLog(t, model.LogTypeConsume, day(0)+hour, "gpt-5.2", 100, 50, 500000, 1)
	seedOverviewLog(t, model.LogTypeConsume, day(0)+11*hour, "claude-sonnet-4.5", 200, 100, 1000000, 2)
	seedOverviewLog(t, model.LogTypeError, day(0)+2*hour, "gpt-5.2", 0, 0, 0, 1)
	// Yesterday log (outside 24h health window at 12:00).
	seedOverviewLog(t, model.LogTypeConsume, day(-1)+hour, "gpt-5.2", 150, 50, 500000, 1)
	// Three days ago log (inside 7d summary range).
	seedOverviewLog(t, model.LogTypeConsume, day(-3)+hour, "gpt-5.2", 50, 25, 250000, 1)

	// Top-ups: today 100, yesterday 40, three days ago 200; pending excluded.
	seedOverviewTopUp(t, "t-today", common.TopUpStatusSuccess, 100, day(0)+hour)
	seedOverviewTopUp(t, "t-yesterday", common.TopUpStatusSuccess, 40, day(-1)+hour)
	seedOverviewTopUp(t, "t-pending", common.TopUpStatusPending, 999, day(0)+hour)
	seedOverviewTopUp(t, "t-old", common.TopUpStatusSuccess, 200, day(-3)+hour)

	live, err := GetAdminOverviewLive()
	require.NoError(t, err)
	assert.EqualValues(t, 2, live.Today.NewUsers)
	assert.Equal(t, 100.0, live.Today.NewUsersDeltaPct)
	assert.EqualValues(t, 300, live.Today.InputTokens)
	assert.EqualValues(t, 150, live.Today.OutputTokens)
	assert.EqualValues(t, 450, live.Today.TotalTokens)
	assert.Equal(t, 125.0, live.Today.TokensDeltaPct)
	assert.Equal(t, 100.0, live.Today.RevenueUSD)
	assert.Equal(t, 150.0, live.Today.RevenueDeltaPct)
	assert.Equal(t, 3.0, live.Today.ConsumedUSD)
	assert.Equal(t, 97.0, live.Today.ProfitUSD)
	assert.Equal(t, 148.7, live.Today.ProfitDeltaPct)
	assert.Equal(t, 97.0, live.Today.ProfitMarginPct)
	assert.EqualValues(t, 1, live.Today.Orders)
	assert.EqualValues(t, now.Unix(), live.UpdatedAt)

	summary, err := GetAdminOverviewSummary("7d")
	require.NoError(t, err)
	assert.Equal(t, "7d", summary.Range)
	assert.EqualValues(t, 5, summary.Totals.UsersTotal)
	assert.Equal(t, 150.0, summary.Totals.UsersDeltaPct)
	assert.EqualValues(t, 500, summary.Totals.Tokens.Input)
	assert.EqualValues(t, 225, summary.Totals.Tokens.Output)
	assert.EqualValues(t, 725, summary.Totals.Tokens.Total)
	assert.Equal(t, 340.0, summary.Totals.RevenueUSD)
	assert.Equal(t, 4.5, summary.Totals.ConsumedUSD)
	assert.Equal(t, 335.5, summary.Totals.ProfitUSD)
	assert.Equal(t, 98.7, summary.Totals.ProfitMarginPct)
	assert.Len(t, summary.Trend.Dates, 7)
	assert.Equal(t, "2026-12-11", summary.Trend.Dates[0])
	assert.Equal(t, "2026-12-17", summary.Trend.Dates[6])
	assert.Equal(t, []int64{0, 0, 0, 50, 0, 150, 300}, summary.Trend.Token.Input)
	assert.Equal(t, []int64{0, 0, 0, 25, 0, 50, 150}, summary.Trend.Token.Output)
	assert.Equal(t, []float64{0, 0, 0, 200, 0, 40, 100}, summary.Trend.Money.RevenueUSD)
	assert.Equal(t, []float64{0, 0, 0, 0.5, 0, 1, 3}, summary.Trend.Money.ConsumedUSD)
	assert.Equal(t, []int64{0, 0, 0, 0, 0, 1, 2}, summary.Trend.User.NewUsers)
	assert.Equal(t, []int64{0, 0, 0, 0, 0, 1, 2}, summary.NewUsers7d.Values)

	require.Len(t, summary.TopModels, 2)
	assert.Equal(t, "gpt-5.2", summary.TopModels[0].Model)
	assert.EqualValues(t, 425, summary.TopModels[0].Tokens)
	assert.Equal(t, 2.5, summary.TopModels[0].CostUSD)
	assert.Equal(t, 58.6, summary.TopModels[0].SharePct)

	require.Len(t, summary.ChannelHealth, 2)
	assert.Equal(t, "OpenAI 主渠道", summary.ChannelHealth[0].Name)
	assert.EqualValues(t, 2, summary.ChannelHealth[0].Calls)
	assert.Equal(t, 50.0, summary.ChannelHealth[0].SuccessRate)
	assert.Equal(t, "warn", summary.ChannelHealth[0].Status)
	assert.Equal(t, "Claude 官方", summary.ChannelHealth[1].Name)
	assert.EqualValues(t, 1, summary.ChannelHealth[1].Calls)
	assert.Equal(t, 100.0, summary.ChannelHealth[1].SuccessRate)
	assert.Equal(t, "good", summary.ChannelHealth[1].Status)

	summary30, err := GetAdminOverviewSummary("30d")
	require.NoError(t, err)
	assert.Len(t, summary30.Trend.Dates, 30)
	assert.EqualValues(t, 725, summary30.Totals.Tokens.Total)
}

func TestAdminOverviewLiveCacheAndEmptyData(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	setupAdminOverviewTest(t, now)
	todayStart := adminOverviewDayStart(now).Unix()

	emptyLive, err := GetAdminOverviewLive()
	require.NoError(t, err)
	assert.EqualValues(t, 0, emptyLive.Today.NewUsers)
	assert.Equal(t, 0.0, emptyLive.Today.ProfitUSD)
	assert.Equal(t, 0.0, emptyLive.Today.ProfitMarginPct)

	emptySummary, err := GetAdminOverviewSummary("7d")
	require.NoError(t, err)
	assert.Empty(t, emptySummary.TopModels)
	assert.Empty(t, emptySummary.ChannelHealth)
	assert.EqualValues(t, 0, emptySummary.Totals.Tokens.Total)

	// Fill today's data, then confirm the 2s cache still returns the old snapshot.
	seedOverviewUser(t, "cached-user", todayStart+60)
	seedOverviewLog(t, model.LogTypeConsume, todayStart+120, "m", 10, 5, 500000, 0)
	cached, err := GetAdminOverviewLive()
	require.NoError(t, err)
	assert.EqualValues(t, 0, cached.Today.NewUsers, "live response within TTL must come from cache")

	adminOverviewNow = func() time.Time { return now.Add(3 * time.Second) }
	fresh, err := GetAdminOverviewLive()
	require.NoError(t, err)
	assert.EqualValues(t, 1, fresh.Today.NewUsers)
	assert.EqualValues(t, 15, fresh.Today.TotalTokens)
	assert.Equal(t, fmt.Sprintf("%d", now.Add(3*time.Second).Unix()), fmt.Sprintf("%d", fresh.UpdatedAt))

	// Invalid range falls back to 7d.
	fallback, err := GetAdminOverviewSummary("bad")
	require.NoError(t, err)
	assert.Equal(t, "7d", fallback.Range)
}

func TestAdminOverviewDatabaseMatrix(t *testing.T) {
	cases := []struct {
		name string
		env  string
		open func(string) gorm.Dialector
	}{
		{"mysql", "ADMIN_OVERVIEW_MYSQL_DSN", func(dsn string) gorm.Dialector { return mysql.Open(dsn) }},
		{"postgres", "ADMIN_OVERVIEW_POSTGRES_DSN", func(dsn string) gorm.Dialector { return postgres.Open(dsn) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if dsn == "" {
				t.Skip(tc.env + " is not configured")
			}
			now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
			previousDB, previousLogDB := model.DB, model.LOG_DB
			previousQuotaPerUnit := common.QuotaPerUnit
			previousNow := adminOverviewNow
			db, err := gorm.Open(tc.open(dsn), &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			require.NoError(t, db.Migrator().DropTable(&model.Log{}, &model.TopUp{}, &model.User{}, &model.Channel{}))
			require.NoError(t, db.AutoMigrate(&model.User{}, &model.Log{}, &model.TopUp{}, &model.Channel{}))
			model.DB = db
			model.LOG_DB = db
			common.QuotaPerUnit = 500000
			adminOverviewNow = func() time.Time { return now }
			resetAdminOverviewCaches()
			t.Cleanup(func() {
				resetAdminOverviewCaches()
				adminOverviewNow = previousNow
				common.QuotaPerUnit = previousQuotaPerUnit
				model.DB, model.LOG_DB = previousDB, previousLogDB
				_ = sqlDB.Close()
			})

			todayStart := adminOverviewDayStart(now).Unix()
			seedOverviewUser(t, "matrix-user", todayStart+60)
			require.NoError(t, model.DB.Create(&model.Channel{Id: 1, Name: "matrix-channel", Key: "k"}).Error)
			seedOverviewLog(t, model.LogTypeConsume, todayStart+120, "matrix-model", 100, 50, 500000, 1)
			seedOverviewTopUp(t, "matrix-topup", common.TopUpStatusSuccess, 100, todayStart+180)

			live, err := GetAdminOverviewLive()
			require.NoError(t, err)
			assert.EqualValues(t, 1, live.Today.NewUsers)
			assert.EqualValues(t, 150, live.Today.TotalTokens)
			assert.Equal(t, 100.0, live.Today.RevenueUSD)
			assert.Equal(t, 1.0, live.Today.ConsumedUSD)
			assert.Equal(t, 99.0, live.Today.ProfitUSD)
			assert.EqualValues(t, 1, live.Today.Orders)

			summary, err := GetAdminOverviewSummary("7d")
			require.NoError(t, err)
			assert.EqualValues(t, 1, summary.Totals.UsersTotal)
			assert.EqualValues(t, 150, summary.Totals.Tokens.Total)
			assert.Equal(t, 100.0, summary.Totals.RevenueUSD)
			assert.Equal(t, 99.0, summary.Totals.ProfitUSD)
			require.Len(t, summary.TopModels, 1)
			assert.Equal(t, "matrix-model", summary.TopModels[0].Model)
			assert.EqualValues(t, 150, summary.TopModels[0].Tokens)
			require.Len(t, summary.ChannelHealth, 1)
			assert.Equal(t, "matrix-channel", summary.ChannelHealth[0].Name)
			assert.Equal(t, 100.0, summary.ChannelHealth[0].SuccessRate)
			assert.Equal(t, "good", summary.ChannelHealth[0].Status)
		})
	}
}
