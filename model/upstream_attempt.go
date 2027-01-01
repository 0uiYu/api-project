package model

import (
	"errors"
	"fmt"
	"github.com/0uiYu/api-project/common"
	"gorm.io/gorm"
	"math"
	"time"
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
	total := 0.0
	s.Purchase = nil
	for _, row := range attempts {
		if row.Cost == nil {
			return nil
		}
		total += *row.Cost
	}
	s.Purchase = &total
	return nil
}
func ReviewAttempt(channel int, id int64, amount float64, reviewer int, resolve bool) error {
	if amount < 0 || amount > 1e9 || math.IsNaN(amount) || reviewer <= 0 {
		return errors.New("invalid review")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var a UpstreamRequestAttempt
		if err := lockForUpdate(tx).Where("id=? AND channel_id=? AND created<=?", id, channel, common.GetTimestamp()-60).First(&a).Error; err != nil {
			return err
		}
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
				return tx.Model(&a).Updates(map[string]any{"state": "disputed", "reviewed_by": reviewer, "reported_cost": amount}).Error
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
		var rows []UpstreamRequestAttempt
		if err := tx.Where("request_id=?", a.RequestID).Find(&rows).Error; err != nil {
			return err
		}
		total := 0.0
		for _, row := range rows {
			if row.Cost == nil {
				return nil
			}
			total += *row.Cost
		}
		if LOG_DB != DB {
			return errors.New("separate log database requires manual reconciliation")
		}
		if err := tx.Model(&TextSettlement{}).Where("request_id=?", a.RequestID).Update("purchase", total).Error; err != nil {
			return err
		}
		return tx.Model(&Log{}).Where("request_id=? AND type=?", a.RequestID, LogTypeConsume).Update("purchase_usd", total).Error
	})
}
