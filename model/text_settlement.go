package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/0uiYu/api-project/common"
	"gorm.io/gorm"
)

const (
	Held              = "PRE_DEDUCTED"
	Processing        = "PROCESSING"
	PendingSettlement = "PENDING_SETTLEMENT"
	Reconciling       = "RECONCILING"
	Settled           = "SETTLED"
	Refunded          = "REFUNDED"
)

var ErrOutstanding = errors.New("unpaid usage pending review")
var ErrWalletHold = errors.New("wallet quota insufficient")
var ErrTokenHold = errors.New("token quota insufficient")
var ErrSettlementConflict = errors.New("settlement no longer active")

// TextSettlement contains no bearer credentials or response content.
// Payload temporarily stores the same metadata as the consume log.
type TextSettlement struct {
	RequestID        string `gorm:"primaryKey;size:64"`
	UserID           int    `gorm:"index:idx_text_debt,priority:1"`
	Uncollected      int    `gorm:"not null;default:0;index:idx_text_debt,priority:2"`
	Reviewed         bool   `gorm:"not null;default:false"`
	TokenID          int
	SubscriptionID   int
	ModelName        string `gorm:"size:255"`
	Reserved         int
	Actual           int
	State            string `gorm:"size:32;index:idx_settlement_due,priority:1"`
	Source           string `gorm:"size:16"`
	Attempt          int
	ChannelID        int
	Due              int64  `gorm:"index:idx_settlement_due,priority:2"`
	Payload          string `gorm:"type:text"`
	Purchase         *float64
	CountersExternal bool
	SyncPending      bool `gorm:"index"`
	CreatedAt        int64
	UpdatedAt        int64
}

func (s *TextSettlement) reserve(tx *gorm.DB, n int, initial bool) error {
	if n <= 0 {
		return nil
	}
	if s.SubscriptionID == 0 {
		r := tx.Model(&User{}).Where("id = ? AND quota >= ?", s.UserID, n).Update("quota", gorm.Expr("quota - ?", n))
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return ErrWalletHold
		}
	} else if !initial {
		if err := ledgerPostConsumeUserSubscriptionDelta(tx, s.SubscriptionID, int64(n)); err != nil {
			return err
		}
	}
	r := tx.Model(&Token{}).Where("id = ? AND user_id = ? AND (unlimited_quota = ? OR remain_quota >= ?)", s.TokenID, s.UserID, true, n).Updates(tokenDelta(n))
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrTokenHold
	}
	return nil
}

func tokenDelta(n int) map[string]any {
	return map[string]any{"remain_quota": gorm.Expr("CASE WHEN unlimited_quota THEN remain_quota ELSE remain_quota - ? END", n), "used_quota": gorm.Expr("used_quota + ?", n), "accessed_time": common.GetTimestamp()}
}

func (s *TextSettlement) refresh() {
	if err := invalidateUserCache(s.UserID); err != nil {
		common.SysError("settlement: invalidate user quota")
		return
	}
	if common.RedisEnabled {
		var token Token
		if err := DB.Unscoped().Select("key").Where("id = ? AND user_id = ?", s.TokenID, s.UserID).First(&token).Error; err != nil {
			return
		}
		if err := invalidateTokenCacheForMutation(token.Key); err != nil {
			common.SysError("settlement: invalidate token quota")
			return
		}
	}
	if s.SyncPending {
		if err := DB.Model(&TextSettlement{}).Where("request_id = ? AND state = ? AND reserved = ?", s.RequestID, s.State, s.Reserved).Update("sync_pending", false).Error; err != nil {
			common.SysError("settlement cache confirmation: " + err.Error())
		}
	}
}

func (s *TextSettlement) Begin(subscription bool) (*SubscriptionPreConsumeResult, error) {
	if s.RequestID == "" || s.UserID <= 0 || s.TokenID <= 0 || s.Reserved < 0 || s.SubscriptionID != 0 || s.State != "" {
		return nil, ErrSettlementConflict
	}
	s.State = Held
	s.Due = common.GetTimestamp() + 7200
	s.SyncPending = true
	var sub *SubscriptionPreConsumeResult
	var now int64
	if subscription {
		now = GetDBTimestamp()
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		// Serialize admission with settlement before taking a consistent debt snapshot.
		var user User
		if err := lockForUpdate(tx).Select("id").First(&user, s.UserID).Error; err != nil {
			return err
		}
		var debt TextSettlement
		r := tx.Select("request_id").Where("user_id = ? AND uncollected > 0 AND reviewed = ?", s.UserID, false).Limit(1).Find(&debt)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected > 0 {
			return ErrOutstanding
		}
		if err := tx.Create(s).Error; err != nil {
			return err
		}
		if subscription {
			var err error
			sub, err = ledgerPreConsumeUserSubscription(tx, s.RequestID, s.UserID, s.ModelName, 0, int64(s.Reserved), now)
			if err != nil {
				return err
			}
			s.SubscriptionID = sub.UserSubscriptionId
			if err := tx.Model(s).Update("subscription_id", s.SubscriptionID).Error; err != nil {
				return err
			}
		}
		return s.reserve(tx, s.Reserved, true)
	})
	if err == nil {
		s.refresh()
	}
	return sub, err
}

func activeTextSettlement(tx *gorm.DB, id string) *gorm.DB {
	return tx.Model(&TextSettlement{}).Where("request_id = ? AND state IN ?", id, []string{Held, Processing})
}
func MarkTextAttempt(id string, channel, attempt int) error {
	r := activeTextSettlement(DB, id).Updates(map[string]any{"state": Processing, "attempt": attempt, "channel_id": channel, "due": common.GetTimestamp() + 7200})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrSettlementConflict
	}
	return nil
}

func ReserveTextDelta(id string, target int) error {
	var s TextSettlement
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(activeTextSettlement(tx, id)).First(&s).Error; err != nil {
			return err
		}
		if target <= s.Reserved {
			return nil
		}
		if err := s.reserve(tx, target-s.Reserved, false); err != nil {
			return err
		}
		s.Reserved = target
		s.SyncPending = true
		return tx.Save(&s).Error
	})
	if err == nil {
		s.refresh()
	}
	return err
}

// Stage a final receipt durably before moving money. A replay cannot replace it.
func StageTextSettlement(id string, quota int, source string, entry *Log) error {
	if quota < 0 || (entry != nil && source == "ACTUAL" && (entry.Quota != quota || entry.Type != LogTypeConsume)) {
		return ErrSettlementConflict
	}
	state, due := PendingSettlement, common.GetTimestamp()
	if source != "ACTUAL" && source != "FIXED" && source != "FAILED" {
		state = Reconciling
		due += int64(min(86400, max(60, common.GetEnvOrDefault("USAGE_RECONCILE_SECONDS", 600))))
		quota = 0
	}
	values := map[string]any{"state": state, "source": source, "actual": quota, "due": due}
	// Audio requests routed through chat already maintain their own usage counters.
	values["counters_external"] = entry == nil && source == "ACTUAL"
	if entry != nil && (common.LogConsumeEnabled || common.DataExportEnabled || BusinessActive()) {
		entry.RequestId = id
		data, err := common.Marshal(entry)
		if err != nil {
			return err
		}
		values["payload"] = string(data)
		values["purchase"] = entry.PurchaseUSD
	}
	query := activeTextSettlement(DB, id)
	if source == "ACTUAL" && entry != nil {
		// A verified late receipt may replace an estimate only before release.
		query = DB.Model(&TextSettlement{}).Where("request_id = ? AND user_id = ? AND token_id = ? AND (state IN ? OR (state = ? AND due > ?))", id, entry.UserId, entry.TokenId, []string{Held, Processing}, Reconciling, common.GetTimestamp())
	}
	r := query.Updates(values)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrSettlementConflict
	}
	if state == Reconciling {
		return nil
	}
	return finalizeText(id)
}

func (s *TextSettlement) apply(tx *gorm.DB, refund bool) error {
	delta := s.Actual - s.Reserved
	var user User
	if err := lockForUpdate(tx.Unscoped()).Select("id", "quota").First(&user, s.UserID).Error; err != nil {
		return err
	}
	if delta > 0 {
		available := user.Quota
		if s.SubscriptionID > 0 {
			var sub UserSubscription
			if err := lockForUpdate(tx).First(&sub, s.SubscriptionID).Error; err != nil {
				return err
			}
			available = delta
			if sub.AmountTotal > 0 {
				available = int(min(int64(delta), sub.AmountTotal-sub.AmountUsed))
			}
		}
		var key Token
		if err := lockForUpdate(tx.Unscoped()).Select("remain_quota", "unlimited_quota").Where("id = ? AND user_id = ?", s.TokenID, s.UserID).First(&key).Error; err != nil {
			return err
		}
		if !key.UnlimitedQuota {
			available = min(available, key.RemainQuota)
		}
		extra := max(0, min(delta, available))
		s.Uncollected = delta - extra
		delta = extra
	}
	if s.SubscriptionID > 0 {
		if err := ledgerPostConsumeUserSubscriptionDelta(tx, s.SubscriptionID, int64(delta)); err != nil {
			return err
		}
		if refund {
			if err := tx.Model(&SubscriptionPreConsumeRecord{}).Where("request_id = ?", s.RequestID).Update("status", "refunded").Error; err != nil {
				return err
			}
		}
	}
	updates := map[string]any{}
	if s.SubscriptionID == 0 && delta != 0 {
		updates["quota"] = gorm.Expr("quota - ?", delta)
	}
	if !refund && !s.CountersExternal {
		updates["used_quota"] = gorm.Expr("used_quota + ?", s.Actual-s.Uncollected)
		updates["request_count"] = gorm.Expr("request_count + 1")
	}
	if len(updates) > 0 {
		r := tx.Unscoped().Model(&User{}).Where("id = ?", s.UserID).Updates(updates)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return errors.New("settlement user missing")
		}
	}
	if delta != 0 {
		r := tx.Unscoped().Model(&Token{}).Where("id = ? AND user_id = ?", s.TokenID, s.UserID).Updates(tokenDelta(delta))
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return errors.New("settlement token missing")
		}
	}
	if !refund && !s.CountersExternal && s.Actual > s.Uncollected && s.ChannelID > 0 {
		if err := tx.Model(&Channel{}).Where("id = ?", s.ChannelID).Update("used_quota", gorm.Expr("used_quota + ?", s.Actual-s.Uncollected)).Error; err != nil {
			return err
		}
	}
	return nil
}

func finalizeText(id string) error {
	var s TextSettlement
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("request_id = ?", id).First(&s).Error; err != nil {
			return err
		}
		if s.State == Settled || s.State == Refunded || s.Due > common.GetTimestamp() {
			return nil
		}
		refund := s.State != PendingSettlement || (s.Source != "ACTUAL" && s.Source != "FIXED")
		if refund {
			s.Actual = 0
		}
		if err := s.apply(tx, refund); err != nil {
			return err
		}
		s.State = Settled
		if refund {
			s.State = Refunded
		}
		s.SyncPending = true
		if s.Payload != "" {
			var entry Log
			if err := common.UnmarshalJsonStr(s.Payload, &entry); err != nil {
				return err
			}
			if !refund {
				if err := s.applyAttempt(tx, &entry); err != nil {
					return err
				}
			}
			s.restoreLog(&entry)
			if !common.LogConsumeEnabled {
				s.Payload = ""
			} else if LOG_DB == DB {
				if err := tx.Create(&entry).Error; err != nil {
					return err
				}
				s.Payload = ""
			}
			if !refund && common.DataExportEnabled {
				q := QuotaData{UserID: s.UserID, Username: entry.Username, TokenID: s.TokenID, ModelName: entry.ModelName, ChannelID: s.ChannelID, UseGroup: entry.Group, NodeName: common.NodeName, CreatedAt: entry.CreatedAt - entry.CreatedAt%3600, Count: 1, Quota: s.Actual - s.Uncollected, TokenUsed: entry.InputTokens + entry.OutputTokens}
				if err := addSettledUsage(tx, q); err != nil {
					return err
				}
			}
		}
		return tx.Save(&s).Error
	})
	if err != nil {
		return err
	}
	if s.SyncPending {
		s.refresh()
	}
	if s.Payload != "" && (s.State == Settled || s.State == Refunded) && s.Due <= common.GetTimestamp() {
		return deliverTextLog(id)
	}
	return nil
}

// For a separate log store serialize delivery and check request ID after an ambiguous write.
func deliverTextLog(id string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var s TextSettlement
		if err := lockForUpdate(tx).Where("request_id = ?", id).First(&s).Error; err != nil {
			return err
		}
		if s.Payload == "" {
			return nil
		}
		var entry Log
		if err := common.UnmarshalJsonStr(s.Payload, &entry); err != nil {
			return err
		}
		s.restoreLog(&entry)
		store := LOG_DB
		if store == DB {
			store = tx
		}
		var count int64
		if err := store.Model(&Log{}).Where("request_id = ? AND type = ?", id, entry.Type).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := store.Create(&entry).Error; err != nil {
				return err
			}
		}
		return tx.Model(&s).Update("payload", "").Error
	})
}

func RecoverTextSettlements() error {
	var rows []TextSettlement
	err := DB.Select("request_id, state, due").Where("(state IN ? AND due <= ?) OR sync_pending = ? OR (state IN ? AND payload <> '' AND due <= ?)", []string{Held, Processing, PendingSettlement, Reconciling}, common.GetTimestamp(), true, []string{Settled, Refunded}, common.GetTimestamp()).Order("due").Limit(100).Find(&rows).Error
	if err != nil {
		return err
	}
	for _, s := range rows {
		if err := finalizeText(s.RequestID); err != nil {
			// Back off failed work so one bad record cannot starve other due receipts.
			DB.Model(&TextSettlement{}).Where("request_id = ? AND state = ? AND due = ? AND due <= ?", s.RequestID, s.State, s.Due, common.GetTimestamp()).Update("due", common.GetTimestamp()+60)
			common.SysError(fmt.Sprintf("settlement %s recovery failed: %v", s.RequestID, err))
		}
	}
	return nil
}

func RunTextRecovery() {
	for {
		if err := SyncReviewedCosts(); err != nil {
			common.SysError("purchase log sync: " + err.Error())
		}
		if err := RecoverTextSettlements(); err != nil {
			common.SysError("settlement recovery: " + err.Error())
		}
		time.Sleep(30 * time.Second)
	}
}

// Caller holds the account row, serializing writes to each hourly bucket.
func addSettledUsage(tx *gorm.DB, q QuotaData) error {
	var bucket QuotaData
	r := tx.Where("user_id = ? AND username = ? AND model_name = ? AND created_at = ? AND use_group = ? AND token_id = ? AND channel_id = ? AND node_name = ?", q.UserID, q.Username, q.ModelName, q.CreatedAt, q.UseGroup, q.TokenID, q.ChannelID, q.NodeName).Limit(1).Find(&bucket)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return tx.Create(&q).Error
	}
	return tx.Model(&bucket).Updates(map[string]any{"count": gorm.Expr("count + 1"), "quota": gorm.Expr("quota + ?", q.Quota), "token_used": gorm.Expr("token_used + ?", q.TokenUsed)}).Error
}

func (s *TextSettlement) restoreLog(entry *Log) {
	entry.PurchaseUSD = s.Purchase
	if s.Uncollected > 0 {
		entry.Quota = s.Actual - s.Uncollected
		entry.UserChargeUSD = float64(entry.Quota) / common.QuotaPerUnit
		if entry.CostAvailable {
			entry.ReferenceProfitUSD = entry.UserChargeUSD - entry.ReferenceCostUSD
		}
	}
	if s.State == Refunded {
		entry.Type = LogTypeError
		entry.Quota = 0
		entry.UserChargeUSD = 0
		entry.PurchaseUSD = nil
		entry.ReferenceCostUSD = 0
		entry.ReferenceProfitUSD = 0
		entry.CostAvailable = false
		entry.Content = "Incomplete usage: reservation released"
	}
}
