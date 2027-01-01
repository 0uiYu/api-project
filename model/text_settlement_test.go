package model

import (
	"sync"
	"testing"

	"github.com/0uiYu/api-project/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTextSettlementRecoveryAndReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	raw.SetMaxOpenConns(1)
	old, logs := DB, LOG_DB
	cache, export, logEnabled := common.RedisEnabled, common.DataExportEnabled, common.LogConsumeEnabled
	t.Cleanup(func() {
		DB, LOG_DB = old, logs
		common.RedisEnabled, common.DataExportEnabled, common.LogConsumeEnabled = cache, export, logEnabled
		raw.Close()
	})
	DB, LOG_DB = db, db
	common.RedisEnabled, common.DataExportEnabled, common.LogConsumeEnabled = false, true, true
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &Channel{}, &Log{}, &QuotaData{}, &TextSettlement{}))
	require.NoError(t, db.Create(&User{Id: 1, Username: "test", Quota: 1000}).Error)
	require.NoError(t, db.Create(&Token{Id: 1, UserId: 1, Key: "fixture", RemainQuota: 1000}).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "fixture"}).Error)
	begin := func(id string) {
		t.Helper()
		record := TextSettlement{RequestID: id, UserID: 1, TokenID: 1, Reserved: 100}
		_, err := record.Begin(false)
		require.NoError(t, err)
		require.NoError(t, MarkTextAttempt(id, 1, 1))
	}
	entry := func() *Log {
		return &Log{UserId: 1, TokenId: 1, ChannelId: 1, Type: LogTypeConsume, Quota: 60, InputTokens: 140, CacheReadTokens: 120, OutputTokens: 10}
	}
	begin("receipt")
	require.NoError(t, ReserveTextDelta("receipt", 150))
	var group sync.WaitGroup
	results := make(chan error, 8)
	for range cap(results) {
		group.Go(func() { results <- StageTextSettlement("receipt", 60, "ACTUAL", entry()) })
	}
	group.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			assert.ErrorIs(t, err, ErrSettlementConflict)
		}
	}
	require.Equal(t, 1, successes)
	begin("late")
	require.NoError(t, StageTextSettlement("late", 500, "ESTIMATED", entry()))
	require.NoError(t, StageTextSettlement("late", 60, "ACTUAL", entry()))
	begin("missing")
	require.NoError(t, StageTextSettlement("missing", 500, "MISSING", entry()))
	begin("interrupted")
	require.NoError(t, db.Model(&TextSettlement{}).Where("request_id IN ?", []string{"missing", "interrupted"}).Update("due", 1).Error)
	for range 2 {
		require.NoError(t, RecoverTextSettlements())
	}
	assert.ErrorIs(t, StageTextSettlement("missing", 60, "ACTUAL", entry()), ErrSettlementConflict)
	var user User
	var token Token
	var channel Channel
	var bucket QuotaData
	require.NoError(t, db.First(&user, 1).Error)
	require.NoError(t, db.First(&token, 1).Error)
	require.NoError(t, db.First(&channel, 1).Error)
	require.NoError(t, db.First(&bucket).Error)
	assert.Equal(t, 880, user.Quota)
	assert.Equal(t, 880, token.RemainQuota)
	assert.EqualValues(t, 120, channel.UsedQuota)
	assert.Equal(t, 2, bucket.Count)
	assert.Equal(t, 300, bucket.TokenUsed)
	var n int64
	require.NoError(t, db.Model(&Log{}).Where("type = ?", LogTypeConsume).Count(&n).Error)
	assert.EqualValues(t, 2, n)

	begin("shortfall")
	bill := entry()
	bill.Quota = 900
	require.NoError(t, StageTextSettlement("shortfall", 900, "ACTUAL", bill))
	var row TextSettlement
	require.NoError(t, db.First(&row, "request_id = ?", "shortfall").Error)
	assert.Equal(t, 20, row.Uncollected)
	require.NoError(t, db.First(&user, 1).Error)
	require.NoError(t, db.First(&token, 1).Error)
	assert.Zero(t, user.Quota)
	assert.Zero(t, token.RemainQuota)
	var log Log
	require.NoError(t, db.First(&log, "request_id = ?", "shortfall").Error)
	assert.Equal(t, 880, log.Quota)
	_, err = (&TextSettlement{RequestID: "blocked", UserID: 1, TokenID: 1, Reserved: 1}).Begin(false)
	assert.ErrorIs(t, err, ErrOutstanding)
}
