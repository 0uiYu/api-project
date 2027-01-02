package controller

import (
	"math"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelOperationsReport(t *testing.T) {
	for _, dialect := range []struct{ name, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.name, func(t *testing.T) {
			dsn := os.Getenv(dialect.env)
			if dialect.env != "" && dsn == "" {
				t.Skip("test instance not configured")
			}
			db := modelManagementDB(t, dialect.name, dsn)
			require.NoError(t, db.AutoMigrate(&model.ChannelBusiness{}, &model.UpstreamRequestAttempt{}, &model.BalanceChange{}))
			channels := []model.Channel{{Name: "primary", Group: "default", Models: "sample", Status: common.ChannelStatusEnabled}}
			require.Error(t, model.BatchInsertChannelsWithCosts(channels, []model.CostRule{{Mode: "tokens"}}))
			require.NoError(t, model.BatchInsertChannelsWithCosts(channels, []model.CostRule{{Mode: "call", Currency: "USD", Fixed: common.GetPointer(0.02)}}))
			require.NoError(t, db.First(&model.Channel{}, 1).Error)
			b, err := model.BusinessFor(db, 1)
			require.NoError(t, err)
			require.Equal(t, 1, b.Version)
			now := common.GetTimestamp()
			require.NoError(t, db.Create(&[]model.UpstreamRequestAttempt{
				{RequestID: "retry", ChannelID: 1, Attempt: 1, Created: now, Status: 503, Cost: common.GetPointer(0.02), State: "verified"},
				{RequestID: "retry", ChannelID: 2, Attempt: 2, Created: now, Status: 200, Cost: common.GetPointer(0.03), State: "calculated"},
				{RequestID: "other", ChannelID: 1, Attempt: 1, Created: now, State: "pending"},
			}).Error)
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			ctx.Params = gin.Params{{Key: "id", Value: "1"}}
			ctx.Request = httptest.NewRequest("GET", "/api/channel/1/business?request=retry", nil)
			ChannelBusiness(ctx)
			var response struct {
				Success bool
				Data    struct {
					Attempts []model.UpstreamRequestAttempt
					Summary  struct {
						Calls, Covered int
						Spend, Retry   float64
					}
				}
			}
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
			require.True(t, response.Success, rec.Body.String())
			require.Len(t, response.Data.Attempts, 2)
			assert.Equal(t, 1, response.Data.Attempts[0].ChannelID)
			assert.Equal(t, 2, response.Data.Attempts[1].ChannelID)
			assert.Equal(t, 2, response.Data.Summary.Calls)
			assert.Equal(t, 1, response.Data.Summary.Covered)
			assert.InDelta(t, 0.02, response.Data.Summary.Spend, 1e-9)
			assert.InDelta(t, 0.02, response.Data.Summary.Retry, 1e-9)
			logStore, _ := newAuditTestDatabase(t, dialect.name, dsn)
			previous, enabled := model.LOG_DB, common.LogConsumeEnabled
			model.LOG_DB, common.LogConsumeEnabled = logStore, true
			t.Cleanup(func() { model.LOG_DB, common.LogConsumeEnabled = previous, enabled })
			require.NoError(t, db.AutoMigrate(&model.TextSettlement{}))
			var pending model.UpstreamRequestAttempt
			require.NoError(t, db.Where("request_id=?", "other").First(&pending).Error)
			require.NoError(t, db.Model(&pending).Update("created", now-120).Error)
			require.NoError(t, model.ReviewAttempt(1, pending.ID, 0.04, 7, false))
			// Simulate an unavailable log store followed by recovery.
			require.Error(t, model.SyncReviewedCosts())
			require.Error(t, model.ReviewAttempt(1, pending.ID, 0.04, 7, false))
			require.NoError(t, logStore.AutoMigrate(&model.Log{}))
			require.NoError(t, logStore.Create(&model.Log{RequestId: "other", Type: model.LogTypeConsume}).Error)
			require.NoError(t, db.Model(&pending).Update("log_sync_due", now).Error)
			for range 2 {
				require.NoError(t, model.SyncReviewedCosts())
			}
			var entry model.Log
			require.NoError(t, logStore.Where("request_id=?", "other").First(&entry).Error)
			require.NotNil(t, entry.PurchaseUSD)
			assert.InDelta(t, 0.04, *entry.PurchaseUSD, 1e-9)
		})
	}
}

func TestGetDeepSeekBalanceUSD(t *testing.T) {
	tests := []struct {
		name            string
		responseJSON    string
		usdExchangeRate float64
		want            float64
		wantErrContains string
	}{
		{
			name:            "prefers USD when USD precedes CNY",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"12.50"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			want:            12.5,
		},
		{
			name:            "prefers USD when CNY precedes USD",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"},{"currency":"USD","total_balance":"12.50"}]}`,
			usdExchangeRate: 7.3,
			want:            12.5,
		},
		{
			name:            "converts CNY when USD is absent",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			want:            10,
		},
		{
			name:            "returns error when USD and CNY are absent",
			responseJSON:    `{"balance_infos":[{"currency":"EUR","total_balance":"10.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "currency USD or CNY not found",
		},
		{
			name:            "returns USD parse error instead of falling back to CNY",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"invalid"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "invalid syntax",
		},
		{
			name:            "rejects NaN USD balance",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"NaN"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "USD balance must be finite",
		},
		{
			name:            "rejects negative USD balance",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"-1.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "USD balance must be non-negative",
		},
		{
			name:            "rejects positive infinity CNY balance",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"+Inf"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "CNY balance must be finite",
		},
		{
			name:            "rejects negative CNY balance",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"-7.30"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "CNY balance must be non-negative",
		},
		{
			name:            "returns error for non-positive CNY exchange rate",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 0,
			wantErrContains: "USD exchange rate must be greater than zero",
		},
		{
			name:            "rejects NaN CNY exchange rate",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: math.NaN(),
			wantErrContains: "USD exchange rate must be finite",
		},
		{
			name:            "rejects positive infinity CNY exchange rate",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: math.Inf(1),
			wantErrContains: "USD exchange rate must be finite",
		},
		{
			name:            "rejects CNY conversion overflow",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"1.7976931348623157e+308"}]}`,
			usdExchangeRate: math.SmallestNonzeroFloat64,
			wantErrContains: "converted USD balance must be finite",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var response DeepSeekUsageResponse
			require.NoError(t, common.Unmarshal([]byte(test.responseJSON), &response))

			balance, err := getDeepSeekBalanceUSD(response, test.usdExchangeRate)
			if test.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.wantErrContains)
				return
			}

			require.NoError(t, err)
			assert.InDelta(t, test.want, balance, 1e-12)
		})
	}
}
