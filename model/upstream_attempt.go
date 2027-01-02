package model

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/0uiYu/api-project/common"
	"gorm.io/gorm"
)

type UpstreamRequestAttempt struct {
	ID                                   int64
	RequestID                            string `gorm:"size:64;uniqueIndex:request_try"`
	Attempt                              int    `gorm:"uniqueIndex:request_try"`
	ChannelID                            int    `gorm:"index:channel_since,priority:1"`
	Created                              int64  `gorm:"index:channel_since,priority:2"`
	Model                                string
	ProviderID                           string `gorm:"size:255"`
	Snapshot                             string `gorm:"type:text"`
	Version                              int
	Status                               int
	ErrorCode                            string `gorm:"size:32"`
	Latency                              int64
	Input, Output, CacheRead, CacheWrite int
	Cost                                 *float64
	Charge                               int
	State                                string `gorm:"size:24;index"`
	ReviewedBy                           int
	ReportedCost                         *float64
	LogSyncDue                           int64 `gorm:"index"`
}

func StartUpstream(request string, no, id int, name, alias string) (*UpstreamRequestAttempt, error) {
	b, err := BusinessFor(DB, id)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = alias
	}
	rule, err := b.Snapshot(name, alias)
	if err != nil {
		return nil, err
	}
	data, err := common.Marshal(rule)
	if err != nil {
		return nil, err
	}
	a := &UpstreamRequestAttempt{RequestID: request, Attempt: no, ChannelID: id, Model: name, Version: b.Version, Created: common.GetTimestamp(), State: "pending", Snapshot: string(data)}
	return a, DB.Create(a).Error
}
func (a *UpstreamRequestAttempt) Response(status int, provider string, start time.Time) {
	if len(provider) > 250 {
		provider = ""
	}
	code := ""
	if status == 0 {
		code = "transport_error"
	} else if status >= 400 {
		code = fmt.Sprintf("http_%d", status)
	}
	if err := DB.Model(a).Updates(map[string]any{"status": status, "provider_id": provider, "latency": time.Since(start).Milliseconds(), "error_code": code}).Error; err != nil {
		common.SysError("attempt metadata: " + err.Error())
	}
}
func (a *UpstreamRequestAttempt) debit(tx *gorm.DB, delta float64) error {
	if delta == 0 {
		return nil
	}
	b, e := BusinessFor(lockForUpdate(tx), a.ChannelID)
	if e != nil {
		return e
	}
	cfg, e := b.Settings()
	if e != nil || cfg.Monitor != "manual" {
		return e
	}
	if e = b.record(tx, cfg, b.Amount-delta, "cost", a.RequestID); e != nil {
		return e
	}
	return tx.Save(&b).Error
}

// Commit usage and estimated cost with the wallet. Unconfirmed retries stay pending.
func (s *TextSettlement) applyAttempt(tx *gorm.DB, entry *Log) error {
	if !BusinessActive() {
		return nil
	}
	var a UpstreamRequestAttempt
	r := lockForUpdate(tx).Where("request_id=? AND attempt=? AND channel_id=?", s.RequestID, s.Attempt, s.ChannelID).Limit(1).Find(&a)
	if r.Error != nil || r.RowsAffected == 0 {
		return r.Error
	}
	var rule CostRule
	if err := common.UnmarshalJsonStr(a.Snapshot, &rule); err != nil {
		return err
	}
	a.Charge = s.Actual - s.Uncollected
	a.Input = entry.InputTokens
	a.Output = entry.OutputTokens
	a.CacheRead = entry.CacheReadTokens
	a.CacheWrite = entry.CacheWriteTokens
	if a.State == "pending" {
		if a.Input+a.Output > 0 || rule.Mode == "call" {
			a.Cost = rule.Cost(a.Input, a.Output, a.CacheRead, a.CacheWrite)
		}
		if a.Cost != nil {
			a.State = "calculated"
			if err := a.debit(tx, *a.Cost); err != nil {
				return err
			}
		}
	}
	if err := tx.Save(&a).Error; err != nil {
		return err
	}
	var attempts []UpstreamRequestAttempt
	if err := tx.Where("request_id=?", s.RequestID).Find(&attempts).Error; err != nil {
		return err
	}
	s.Purchase = completePurchase(attempts)
	return nil
}
func ReviewAttempt(channel int, id int64, amount float64, reviewer int, resolve bool) error {
	if amount < 0 || amount > 1e9 || math.IsNaN(amount) || reviewer <= 0 {
		return errors.New("invalid review")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		// Serialize reviews of different retries before computing a request total.
		target := tx.Model(&UpstreamRequestAttempt{}).Select("request_id").Where("id=? AND channel_id=? AND created<=?", id, channel, common.GetTimestamp()-60)
		var rows []UpstreamRequestAttempt
		if err := lockForUpdate(tx).Where("request_id IN (?)", target).Order("attempt").Find(&rows).Error; err != nil {
			return err
		}
		index := slices.IndexFunc(rows, func(row UpstreamRequestAttempt) bool { return row.ID == id })
		if index < 0 {
			return gorm.ErrRecordNotFound
		}
		a := rows[index]
		if a.State != "pending" && a.State != "calculated" && a.State != "disputed" {
			return errors.New("already reviewed")
		}
		if resolve != (a.State == "disputed") {
			return errors.New("review state changed, refresh before confirming")
		}
		var pending int64
		if err := tx.Model(&TextSettlement{}).Where("request_id=? AND state NOT IN ?", a.RequestID, []string{Settled, Refunded}).Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return errors.New("settlement pending")
		}
		delta := amount
		if a.Cost != nil {
			delta -= *a.Cost
			// Preserve the estimate until the operator explicitly resolves a discrepancy.
			if a.State == "calculated" && math.Abs(delta) > 1e-9 {
				a.State = "disputed"
				a.ReviewedBy = reviewer
				a.ReportedCost = &amount
				if err := tx.Save(&a).Error; err != nil {
					return err
				}
				return publishPurchase(tx, &a, nil)
			}
		}
		a.Cost = &amount
		a.State = "verified"
		if amount == 0 {
			a.State = "free"
		}
		a.ReviewedBy = reviewer
		if err := a.debit(tx, delta); err != nil {
			return err
		}
		if err := tx.Save(&a).Error; err != nil {
			return err
		}
		rows[index] = a
		return publishPurchase(tx, &a, completePurchase(rows))
	})
}

// A disputed quote remains on the attempt for auditing, but is not a confirmed cost.
func completePurchase(rows []UpstreamRequestAttempt) *float64 {
	if len(rows) == 0 {
		return nil
	}
	total := 0.0
	for _, row := range rows {
		if row.Cost == nil || row.State == "disputed" {
			return nil
		}
		total += *row.Cost
	}
	return &total
}
func publishPurchase(tx *gorm.DB, a *UpstreamRequestAttempt, total *float64) error {
	if err := tx.Model(&TextSettlement{}).Where("request_id=?", a.RequestID).Update("purchase", total).Error; err != nil {
		return err
	}
	if LOG_DB == DB {
		return tx.Model(&Log{}).Where("request_id=? AND type=?", a.RequestID, LogTypeConsume).Update("purchase_usd", total).Error
	}
	if !common.LogConsumeEnabled {
		return nil
	}
	return tx.Model(a).Update("log_sync_due", common.GetTimestamp()).Error
}

func SyncReviewedCosts() error {
	now := common.GetTimestamp()
	var due []UpstreamRequestAttempt
	if err := DB.Select("id,request_id,log_sync_due").Where("log_sync_due > 0 AND log_sync_due <= ?", now).Order("log_sync_due").Limit(100).Find(&due).Error; err != nil {
		return err
	}
	var failures []error
	for _, item := range due {
		// Lock in the same order as ReviewAttempt so a stale delivery cannot overwrite a correction.
		err := DB.Transaction(func(tx *gorm.DB) error {
			var rows []UpstreamRequestAttempt
			if e := lockForUpdate(tx).Where("request_id=?", item.RequestID).Order("attempt").Find(&rows).Error; e != nil {
				return e
			}
			if !slices.ContainsFunc(rows, func(a UpstreamRequestAttempt) bool { return a.ID == item.ID && a.LogSyncDue == item.LogSyncDue }) {
				return nil
			}
			total := completePurchase(rows)
			var e error
			if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
				e = LOG_DB.Exec("ALTER TABLE logs UPDATE purchase_usd = ? WHERE request_id = ? AND type = ? SETTINGS mutations_sync = 1", total, item.RequestID, LogTypeConsume).Error
			} else {
				e = LOG_DB.Model(&Log{}).Where("request_id=? AND type=?", item.RequestID, LogTypeConsume).Update("purchase_usd", total).Error
			}
			if e != nil {
				return e
			}
			return tx.Model(&UpstreamRequestAttempt{}).Where("request_id=? AND log_sync_due>0", item.RequestID).Update("log_sync_due", 0).Error
		})
		if err != nil {
			failures = append(failures, err)
			if e := DB.Model(&UpstreamRequestAttempt{}).Where("id=? AND log_sync_due=?", item.ID, item.LogSyncDue).Update("log_sync_due", now+60).Error; e != nil {
				return e
			}
		}
	}
	return errors.Join(failures...)
}

func (task *Task) UpdateAttemptCharge(charge int) {
	execution := task.PrivateData.Execution
	if !BusinessActive() || execution == nil || execution.RequestID == "" {
		return
	}
	err := DB.Model(&UpstreamRequestAttempt{}).Where("request_id=? AND channel_id=? AND status >= ? AND status < ?", execution.RequestID, task.ChannelId, 200, 300).Update("charge", charge).Error
	if err != nil {
		common.SysError("task purchase revenue: " + err.Error())
	}
}
