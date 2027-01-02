package model

import (
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/0uiYu/api-project/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestChannelBusinessMatrix(t *testing.T) {
	for _, name := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(name, func(t *testing.T) {
			var driver gorm.Dialector = sqlite.Open(":memory:")
			if name == "mysql" {
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN unset")
				}
				driver = mysql.Open(dsn)
			}
			if name == "postgres" {
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN unset")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("biz%d_", os.Getpid())}})
			require.NoError(t, err)
			raw, err := db.DB()
			require.NoError(t, err)
			raw.SetMaxOpenConns(1)
			oldDB, oldType, active, oldRedis := DB, common.MainDatabaseType(), BusinessActive(), common.RedisEnabled
			oldLogs := LOG_DB
			DB, LOG_DB = db, db
			common.SetMainDatabaseType(common.DatabaseType(name))
			common.RedisEnabled = false
			EnableChannelBusiness()
			tables := []any{&ChannelBusiness{}, &BalanceChange{}, &UpstreamRequestAttempt{}, &TextSettlement{}, &Log{}}
			t.Cleanup(func() {
				DB = oldDB
				LOG_DB = oldLogs
				common.RedisEnabled = oldRedis
				businessReady.Store(active)
				common.SetMainDatabaseType(oldType)
				assert.NoError(t, db.Migrator().DropTable(tables...))
				assert.NoError(t, raw.Close())
			})
			query := "SELECT version()"
			if name == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(query).Row().Scan(&version))
			t.Log(version)
			require.NoError(t, db.AutoMigrate(tables...))
			ch := &Channel{Id: 42}
			cfg, err := (ChannelBusiness{}).Settings()
			require.NoError(t, err)
			cfg.Monitor = "api"
			cfg.Capacity = 1
			cfg.Rules = []CostRule{{Mode: "call", Fixed: common.GetPointer(2.0), Currency: "USD"}}
			require.NoError(t, SaveBusiness(ch, cfg, 0, nil, false))
			require.NoError(t, SyncBalance(42, 1, 10, false))
			require.NoError(t, SyncBalance(42, 1, 0, true))
			b, err := BusinessFor(db, 42)
			require.NoError(t, err)
			assert.Equal(t, 10.0, b.Amount)
			assert.False(t, b.Paused)
			require.NoError(t, SyncBalance(42, 1, 0, false))
			_, err = AcquireChannel(42, "stopped")
			require.ErrorIs(t, err, ErrCapacity)
			require.NoError(t, SyncBalance(42, 1, 4, false))
			release, err := AcquireChannel(42, "first")
			require.NoError(t, err)
			_, err = AcquireChannel(42, "second")
			assert.ErrorIs(t, err, ErrCapacity)
			release()
			ChannelHealth(42, 429)
			_, err = AcquireChannel(42, "cooling")
			require.ErrorIs(t, err, ErrCapacity)
			require.NoError(t, db.Model(&ChannelBusiness{}).Where("channel_id=?", 42).Update("cool_until", common.GetTimestamp()-1).Error)
			probe, err := AcquireChannel(42, "trial")
			require.NoError(t, err)
			probe()
			_, err = AcquireChannel(42, "parallel")
			require.ErrorIs(t, err, ErrCapacity)
			ChannelHealth(42, 200)
			cfg.Monitor = "manual"
			require.NoError(t, SaveBusiness(ch, cfg, 1, common.GetPointer(2.0), false))
			require.Error(t, SyncBalance(42, 1, 100, false))
			receipt, err := StartUpstream("purchase", 1, 42, "test", "")
			require.NoError(t, err)
			require.NoError(t, db.AutoMigrate(tables...))
			cfg.Rules[0].Fixed = common.GetPointer(3.0)
			require.NoError(t, SaveBusiness(ch, cfg, 2, nil, false))
			s := TextSettlement{RequestID: "purchase", Attempt: 1, ChannelID: 42}
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return s.applyAttempt(tx, &Log{}) }))
				require.NotNil(t, s.Purchase)
				assert.Equal(t, 2.0, *s.Purchase)
			}
			b, err = BusinessFor(db, 42)
			require.NoError(t, err)
			assert.Zero(t, b.Amount)
			assert.True(t, b.Paused)
			require.NoError(t, PopulateChannelOperations([]*Channel{ch}))
			require.NotNil(t, ch.Operations.Today)
			assert.Equal(t, 2.0, *ch.Operations.Today)
			assert.True(t, ch.Operations.Paused)
			require.NoError(t, db.Model(receipt).Update("created", common.GetTimestamp()-120).Error)
			initialCost := 2.0
			reviewedLog := Log{RequestId: receipt.RequestID, Type: LogTypeConsume, PurchaseUSD: &initialCost}
			require.NoError(t, db.Create(&reviewedLog).Error)
			require.NoError(t, ReviewAttempt(42, receipt.ID, 1.5, 7, false))
			var disputed Log
			require.NoError(t, db.Where("request_id=?", receipt.RequestID).First(&disputed).Error)
			require.Nil(t, disputed.PurchaseUSD)
			require.Error(t, ReviewAttempt(42, receipt.ID, 1.5, 7, false))
			require.NoError(t, ReviewAttempt(42, receipt.ID, 1.5, 7, true))
			var confirmed Log
			require.NoError(t, db.Where("request_id=?", receipt.RequestID).First(&confirmed).Error)
			require.NotNil(t, confirmed.PurchaseUSD)
			assert.Equal(t, 1.5, *confirmed.PurchaseUSD)
			require.Error(t, ReviewAttempt(42, receipt.ID, 1.5, 7, true))
			b, err = BusinessFor(db, 42)
			require.NoError(t, err)
			assert.Equal(t, 0.5, b.Amount)
			assert.False(t, b.Paused)
			if name == "sqlite" {
				server := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: server.Addr()})
				oldClient := common.RDB
				common.RedisEnabled, common.RDB = true, client
				t.Cleanup(func() { common.RDB = oldClient; require.NoError(t, client.Close()) })
				cfg.Capacity = 10
				require.NoError(t, SaveBusiness(ch, cfg, 3, nil, false))
				type admission struct {
					release func()
					err     error
				}
				results := make(chan admission, 100)
				for i := range cap(results) {
					go func() {
						release, err := AcquireChannel(42, fmt.Sprint(i))
						results <- admission{release, err}
					}()
				}
				var releases []func()
				for range cap(results) {
					res := <-results
					if res.err != nil {
						assert.ErrorIs(t, res.err, ErrCapacity)
						continue
					}
					releases = append(releases, res.release)
				}
				assert.Len(t, releases, 10)
				for _, release := range releases {
					release()
				}
				release, err := AcquireChannel(42, "next")
				require.NoError(t, err)
				release()
			}
		})
	}
}

func TestChannelPurchaseSnapshot(t *testing.T) {
	old, updated := pricingMap, lastGetPricingTime
	t.Cleanup(func() { pricingMap, lastGetPricingTime = old, updated })
	price := 2.0
	pricingMap = []Pricing{{ModelName: "known", OfficialInputPrice: &price}}
	lastGetPricingTime = time.Now()
	b := ChannelBusiness{Config: `{"Rules":[{"Mode":"official","Input":9},{"Model":"custom","Mode":"tokens","Input":7,"Output":14,"Read":3.5,"Currency":"CNY","FX":7}]}`}
	missing, err := b.Snapshot("unknown", "")
	require.NoError(t, err)
	assert.Nil(t, missing.Cost(100, 0, 0, 0))
	known, err := b.Snapshot("known", "")
	require.NoError(t, err)
	cost := known.Cost(1000000, 0, 0, 0)
	require.NotNil(t, cost)
	assert.Equal(t, 2.0, *cost)
	custom, err := b.Snapshot("custom", "")
	require.NoError(t, err)
	cost = custom.Cost(1000000, 500000, 500000, 0)
	require.NotNil(t, cost)
	assert.InDelta(t, 1.75, *cost, 1e-10)
	assert.Nil(t, custom.Cost(0, 0, 0, 0))
	assert.Nil(t, custom.Cost(1, 0, math.MaxInt, 1))
	assert.Nil(t, custom.Cost(1, 0, 0, 1))
}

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
	results := make(chan error, 100)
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
