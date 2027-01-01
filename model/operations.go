package model

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"

	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/constant"
	"gorm.io/gorm"
)

// Acquisition costs are independent of customer pricing. Keys are channel ID
// and logged model. A missing value must not turn into a zero-cost purchase.
type purchaseRate struct {
	PerCall         *float64 `json:"per_call"`
	ReferenceFactor *float64 `json:"reference_factor"`
}

var purchaseRates = sync.OnceValue(func() map[string]purchaseRate {
	rates := map[string]purchaseRate{}
	if raw := os.Getenv("OPERATIONS_PURCHASE_USD"); raw != "" {
		if err := common.UnmarshalJsonStr(raw, &rates); err != nil {
			common.SysError("Invalid OPERATIONS_PURCHASE_USD configuration")
			return nil
		}
	}
	return rates
})

func purchaseSnapshot(p RecordConsumeLogParams) *float64 {
	rates := purchaseRates()
	if len(rates) == 0 {
		return nil
	}
	r, ok := rates[fmt.Sprintf("%d:%s", p.ChannelId, p.ModelName)]
	if !ok || (r.PerCall == nil) == (r.ReferenceFactor == nil) {
		return nil
	}
	var cost float64
	if r.PerCall != nil {
		cost = *r.PerCall
	} else {
		if !p.CostAvailable || *r.ReferenceFactor < 0 {
			return nil
		}
		cost = p.ReferenceCostUSD * *r.ReferenceFactor
	}
	if cost < 0 || math.IsInf(cost, 0) || math.IsNaN(cost) {
		return nil
	}
	return &cost
}

type OpsTotals struct {
	Calls     int64
	Failures  int64
	Refunds   int64
	Quota     int64
	Purchased int64
	Purchase  float64
	Known     int64
	Reference float64
	Seconds   int64
}
type OpsGroup struct {
	OpsTotals `gorm:"embedded"`
	Label     string
	Entity    int
	Balance   *int64
}
type OpsPoint struct {
	OpsTotals `gorm:"embedded"`
	Bucket    int64
	Credit    int64
	Missing   int64
}
type OpsReport struct {
	Start, End, Step            int64
	Unit                        float64
	ErrorsEnabled               bool
	Current, Previous           OpsPoint
	Trend                       []OpsPoint
	Models, Customers, Channels []OpsGroup
	Payments                    []struct {
		Method                  string
		Credit, Missing, Orders int64
	}
}

const opsFields = `count(case when type=2 then 1 end) as calls,
 count(case when type=5 then 1 end) as failures,
 count(case when type=6 then 1 end) as refunds,
 coalesce(sum(case when type=2 then quota when type=6 then -quota else 0 end),0) as quota,
 count(purchase_usd) as purchased, coalesce(sum(purchase_usd),0) as purchase,
 count(case when cost_available then 1 end) as known,
 coalesce(sum(case when cost_available then reference_cost_usd else 0 end),0) as reference,
 coalesce(sum(case when type=2 then use_time else 0 end),0) as seconds`
const creditFields = `coalesce(sum(credited_quota),0) as credit, count(case when credited_quota is null or credited_quota=0 then 1 end) as missing`

func opsLogs(ctx context.Context, start, end int64) *gorm.DB {
	return LOG_DB.WithContext(ctx).Model(&Log{}).Where("created_at >= ? AND created_at < ? AND type IN ?", start, end, []int{LogTypeConsume, LogTypeError, LogTypeRefund})
}
func opsPayments(ctx context.Context, start, end int64) *gorm.DB {
	return DB.WithContext(ctx).Model(&TopUp{}).Where("status=? AND complete_time>=? AND complete_time<?", common.TopUpStatusSuccess, start, end)
}
func OperationsReport(ctx context.Context, start, end, step, priorEnd int64) (*OpsReport, error) {
	if !common.LogConsumeEnabled {
		return nil, errors.New("consume logging disabled")
	}
	r := &OpsReport{Start: start, End: end, Step: step, Unit: common.QuotaPerUnit, ErrorsEnabled: constant.ErrorLogEnabled}
	for i, stop := range []int64{end, priorEnd} {
		point := []*OpsPoint{&r.Current, &r.Previous}[i]
		begin := stop - (end - start)
		if err := opsLogs(ctx, begin, stop).Select(opsFields).Scan(&point.OpsTotals).Error; err != nil {
			return nil, err
		}
		var credit struct{ Credit, Missing int64 }
		if err := opsPayments(ctx, begin, stop).Select(creditFields).Scan(&credit).Error; err != nil {
			return nil, err
		}
		point.Credit, point.Missing = credit.Credit, credit.Missing
	}
	// Only server-derived integers and fixed column names enter this expression.
	bucket := func(col string) string { return fmt.Sprintf("(%s - ((%s - %d) %% %d))", col, col, start, step) }
	var logs []OpsPoint
	var payments []OpsPoint
	if err := opsLogs(ctx, start, end).Select(bucket("created_at") + " as bucket, " + opsFields).Group("bucket").Scan(&logs).Error; err != nil {
		return nil, err
	}
	if err := opsPayments(ctx, start, end).Select(bucket("complete_time") + " as bucket, " + creditFields).Group("bucket").Scan(&payments).Error; err != nil {
		return nil, err
	}
	r.Trend = make([]OpsPoint, (end-start+step-1)/step)
	for i := range r.Trend {
		r.Trend[i].Bucket = start + int64(i)*step
	}
	for _, p := range logs {
		r.Trend[(p.Bucket-start)/step].OpsTotals = p.OpsTotals
	}
	for _, p := range payments {
		q := &r.Trend[(p.Bucket-start)/step]
		q.Credit, q.Missing = p.Credit, p.Missing
	}
	if err := opsPayments(ctx, start, end).Select("payment_method as method,count(*) as orders," + creditFields).Group("payment_method").Scan(&r.Payments).Error; err != nil {
		return nil, err
	}
	if err := opsLogs(ctx, start, end).Select("model_name as label," + opsFields).Group("model_name").Order("quota desc").Scan(&r.Models).Error; err != nil {
		return nil, err
	}
	if err := opsLogs(ctx, start, end).Select("user_id as entity," + opsFields).Group("user_id").Order("quota desc").Limit(10).Scan(&r.Customers).Error; err != nil {
		return nil, err
	}
	if err := opsLogs(ctx, start, end).Select("channel_id as entity," + opsFields).Group("channel_id").Scan(&r.Channels).Error; err != nil {
		return nil, err
	}
	if len(r.Customers) > 0 {
		var ids []int
		for _, row := range r.Customers {
			ids = append(ids, row.Entity)
		}
		var users []User
		if err := DB.WithContext(ctx).Select("id", "username", "quota").Where("id IN ?", ids).Find(&users).Error; err != nil {
			return nil, err
		}
		for i := range r.Customers {
			for _, u := range users {
				if u.Id == r.Customers[i].Entity {
					v := int64(u.Quota)
					r.Customers[i].Label = u.Username
					r.Customers[i].Balance = &v
				}
			}
		}
	}
	return r, nil
}

type GrowthPeriod struct{ NewUsers, Active, First, Repeat int64 }
type GrowthReport struct {
	Today, Yesterday                GrowthPeriod
	Total, Registered, Called, Paid int64
}

func OperationsUsers(ctx context.Context, day, now int64) (*GrowthReport, error) {
	var report GrowthReport
	db := DB.WithContext(ctx)
	if err := db.Model(&User{}).Count(&report.Total).Error; err != nil {
		return nil, err
	}
	for i, p := range []*GrowthPeriod{&report.Today, &report.Yesterday} {
		start, end := day-int64(i)*86400, now-int64(i)*86400
		if err := db.Model(&User{}).Where("created_at>=? AND created_at<?", start, end).Count(&p.NewUsers).Error; err != nil {
			return nil, err
		}
		if err := opsLogs(ctx, start, end).Where("type=? AND user_id>0", LogTypeConsume).Distinct("user_id").Count(&p.Active).Error; err != nil {
			return nil, err
		}
		payers := opsPayments(ctx, start, end).Select("user_id").Distinct()
		if err := db.Table("(?) as paid", db.Model(&TopUp{}).Select("user_id,min(complete_time) as first_at").Where("status=? AND user_id in (?)", common.TopUpStatusSuccess, payers).Group("user_id")).Select("count(case when first_at>=? then 1 end) as first_time,count(case when first_at<? then 1 end) as repeat_count", start, start).Row().Scan(&p.First, &p.Repeat); err != nil {
			return nil, err
		}
	}
	// Separate databases: pass only bounded batches of user IDs between stores.
	start := day - 6*86400
	var users []User
	err := db.Select("id").Where("created_at>=? AND created_at<?", start, now).FindInBatches(&users, 400, func(_ *gorm.DB, _ int) error {
		ids := make([]int, len(users))
		for i, u := range users {
			ids[i] = u.Id
		}
		report.Registered += int64(len(ids))
		var called []int
		if err := opsLogs(ctx, start, now).Where("type=? AND user_id IN ?", LogTypeConsume, ids).Distinct("user_id").Pluck("user_id", &called).Error; err != nil {
			return err
		}
		report.Called += int64(len(called))
		if len(called) > 0 {
			var paid int64
			if err := opsPayments(ctx, start, now).Where("user_id IN ?", called).Distinct("user_id").Count(&paid).Error; err != nil {
				return err
			}
			report.Paid += paid
		}
		return nil
	}).Error
	return &report, err
}

type OpsChannel struct {
	Id                 int
	Name               string
	Status             int
	Balance            float64
	BalanceUpdatedTime int64
	Manual             bool   `gorm:"-"`
	Risk               string `gorm:"-"`
	Pending            int64  `gorm:"-"`
	RateLimited        bool   `gorm:"-"`
	BelowCost          bool   `gorm:"-"`
	SyncFailed         bool   `gorm:"-"`
	ResponseTime       int
	TestTime           int64
}
type FundingReport struct {
	Channels    []OpsChannel
	Outstanding int64
	Week        OpsTotals
	Stuck       int64
	Unit        float64
}

func OperationsFunds(ctx context.Context, now int64) (*FundingReport, error) {
	r := &FundingReport{Unit: common.QuotaPerUnit}
	db := DB.WithContext(ctx)
	if err := db.Model(&Channel{}).Select("id,name,status,balance,balance_updated_time,response_time,test_time").Order("id").Scan(&r.Channels).Error; err != nil {
		return nil, err
	}
	if BusinessActive() {
		var configs []ChannelBusiness
		if err := db.Find(&configs).Error; err != nil {
			return nil, err
		}
		byID := map[int]ChannelBusiness{}
		for _, b := range configs {
			byID[b.ChannelID] = b
		}
		var totals []struct {
			ChannelID int
			Missing   int64
			Loss      int64
		}
		if err := db.Model(&UpstreamRequestAttempt{}).Where("created >= ? AND created < ?", now-86400, now-60).Select("channel_id, sum(case when cost is null or state='disputed' then 1 else 0 end) as missing, sum(case when cost * ? > charge then 1 else 0 end) as loss", common.QuotaPerUnit).Group("channel_id").Scan(&totals).Error; err != nil {
			return nil, err
		}
		for i := range r.Channels {
			ch := &r.Channels[i]
			b := byID[ch.Id]
			cfg, _ := b.Settings()
			for _, t := range totals {
				if t.ChannelID == ch.Id {
					ch.Pending = t.Missing
					if t.Loss > 0 {
						ch.BelowCost = true
						ch.Risk = "loss"
					} else if t.Missing > 0 {
						ch.Risk = "cost"
					}
					break
				}
			}
			if cfg.Monitor != "" {
				ch.Manual = cfg.Monitor == "manual"
				ch.Balance = b.Amount
				ch.BalanceUpdatedTime = b.Checked
				if b.Checked > 0 && b.Amount <= cfg.Warning {
					ch.Risk = "low"
				}
				if b.Failures >= cfg.SyncFailures {
					ch.SyncFailed = true
					ch.Risk = "sync"
				}
			}
			if b.CoolUntil > now {
				ch.RateLimited = b.LastFault == 429
				ch.Risk = "cooling"
			} else if b.Paused {
				ch.Risk = "paused"
			}
		}
	}
	if err := db.Model(&User{}).Where("quota>0").Select("coalesce(sum(quota),0)").Row().Scan(&r.Outstanding); err != nil {
		return nil, err
	}
	if constant.TaskTimeoutMinutes > 0 {
		if err := db.Model(&Task{}).Where("progress <> ? AND status NOT IN ? AND submit_time < ?", "100%", []TaskStatus{TaskStatusSuccess, TaskStatusFailure}, now-int64(constant.TaskTimeoutMinutes)*60).Count(&r.Stuck).Error; err != nil {
			return nil, err
		}
	}
	if err := opsLogs(ctx, now-604800, now).Select(opsFields).Scan(&r.Week).Error; err != nil {
		return nil, err
	}
	return r, nil
}
