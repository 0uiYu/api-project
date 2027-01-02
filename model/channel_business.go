package model

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/0uiYu/api-project/common"
	"gorm.io/gorm"
)

type ChannelOperations struct {
	Today                                *float64
	Days                                 *float64
	Paused, Cooling, Low, Stale, Unknown bool
}

// PopulateChannelOperations batches balance and spend for the visible page.
func PopulateChannelOperations(channels []*Channel) error {
	if !BusinessActive() || len(channels) == 0 {
		return nil
	}
	ids := make([]int, 0, len(channels))
	for _, ch := range channels {
		ids = append(ids, ch.Id)
	}
	var configs []ChannelBusiness
	if err := DB.Where("channel_id IN ?", ids).Find(&configs).Error; err != nil {
		return err
	}
	byID := make(map[int]ChannelBusiness, len(configs))
	for _, b := range configs {
		byID[b.ChannelID] = b
	}
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	yesterday := now.Unix() - 86400
	type spend struct {
		ChannelID        int
		Today, Rolling   float64
		Missing, Pending int64
	}
	var totals []spend
	err := DB.Model(&UpstreamRequestAttempt{}).Where("channel_id IN ? AND created >= ?", ids, min(midnight, yesterday)).
		Select(`channel_id,
		sum(case when created >= ? then coalesce(cost,0) else 0 end) as today,
		sum(case when created >= ? then coalesce(cost,0) else 0 end) as rolling,
		sum(case when created >= ? and (cost is null or state='disputed') then 1 else 0 end) as missing,
		sum(case when created >= ? and (cost is null or state='disputed') then 1 else 0 end) as pending`, midnight, yesterday, midnight, yesterday).
		Group("channel_id").Scan(&totals).Error
	if err != nil {
		return err
	}
	costs := make(map[int]spend, len(totals))
	for _, s := range totals {
		costs[s.ChannelID] = s
	}
	for _, ch := range channels {
		b := byID[ch.Id]
		cfg, err := b.Settings()
		if err != nil {
			return err
		}
		if cfg.Monitor != "" {
			ch.Balance, ch.BalanceUpdatedTime = b.Amount, b.Checked
		}
		op := &ChannelOperations{Paused: b.Paused, Cooling: b.CoolUntil > now.Unix(), Stale: b.Failures > 0, Unknown: ch.BalanceUpdatedTime == 0, Low: cfg.Monitor != "" && b.Checked > 0 && b.Amount <= cfg.Warning}
		s := costs[ch.Id]
		if s.Missing == 0 {
			op.Today = &s.Today
		}
		if !op.Unknown && !op.Stale && s.Pending == 0 && s.Rolling > 0 {
			days := max(0, ch.Balance) / s.Rolling
			op.Days = &days
		}
		ch.Operations = op
	}
	return nil
}

// One versioned document per channel keeps the default and model overrides atomic.
type ChannelBusiness struct {
	ChannelID int `gorm:"primaryKey;autoIncrement:false"`
	Version   int
	Config    string `gorm:"type:text"`
	Amount    float64
	Checked   int64
	NextCheck int64 `gorm:"index"`
	Failures  int
	Paused    bool
	CoolUntil int64
	Faults    int
	LastFault int
}
type BalanceChange struct {
	ID        int64
	ChannelID int `gorm:"index"`
	At        int64
	Kind      string
	Delta     float64
	Amount    float64
	Ref       string
}
type CostRule struct {
	Model                                     string
	Mode                                      string
	Factor, Input, Output, Read, Write, Fixed *float64
	Currency                                  string
	FX                                        float64 // units per USD
}
type BusinessConfig struct {
	EffectiveAt                  int64
	SyncFailures                 int
	Rules                        []CostRule
	Monitor                      string
	Minutes                      int
	Warning, Stop                float64
	Resume                       bool
	Capacity, Failures, Cooldown int
}

var businessReady atomic.Bool

func EnableChannelBusiness() func() {
	previous := businessReady.Swap(true)
	return func() { businessReady.Store(previous) }
}
func BusinessActive() bool { return businessReady.Load() }
func (b ChannelBusiness) Settings() (BusinessConfig, error) {
	cfg := BusinessConfig{Minutes: 10, Resume: true, Failures: 3, SyncFailures: 3, Cooldown: 60}
	if b.Config != "" {
		if err := common.UnmarshalJsonStr(b.Config, &cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}
func BusinessFor(tx *gorm.DB, id int) (ChannelBusiness, error) {
	b := ChannelBusiness{ChannelID: id}
	err := tx.Where("channel_id = ?", id).Limit(1).Find(&b).Error
	return b, err
}
func (cfg BusinessConfig) Validate(ch *Channel) error {
	if cfg.SyncFailures < 0 || cfg.SyncFailures > 100 {
		return errors.New("invalid sync failure threshold")
	}
	if cfg.Monitor != "" && cfg.Monitor != "api" && cfg.Monitor != "manual" || cfg.Monitor == "api" && ch.ChannelInfo.IsMultiKey {
		return errors.New("invalid monitor or multi-key channel")
	}
	if cfg.Minutes < 1 || cfg.Minutes > 1440 || cfg.Capacity < 0 || cfg.Capacity > 100000 || cfg.Warning < 0 || cfg.Stop < 0 || cfg.Warning < cfg.Stop || cfg.Failures < 1 || cfg.Failures > 100 || cfg.Cooldown < 1 || cfg.Cooldown > 86400 {
		return errors.New("invalid thresholds or limits")
	}
	seen := map[string]bool{}
	for _, r := range cfg.Rules {
		if seen[r.Model] || len(r.Model) > 255 || strings.TrimSpace(r.Model) != r.Model {
			return errors.New("duplicate or invalid model")
		}
		seen[r.Model] = true
		for _, v := range []*float64{r.Input, r.Output, r.Read, r.Write, r.Factor, r.Fixed} {
			if v != nil && (math.IsNaN(*v) || *v < 0 || *v > 1e9) {
				return errors.New("invalid price")
			}
		}
		switch r.Mode {
		case "official":
			continue
		case "factor":
			if r.Factor == nil || *r.Factor <= 0 {
				return errors.New("expected positive factor")
			}
			continue
		case "tokens":
			if r.Input == nil || r.Output == nil {
				return errors.New("missing token price")
			}
		case "call":
			if r.Fixed == nil {
				return errors.New("missing call price")
			}
		default:
			return errors.New("invalid cost mode")
		}
		if r.Currency != "USD" && r.Currency != "CNY" || r.Currency == "CNY" && (r.FX < 0.000001 || r.FX > 1e6) {
			return errors.New("invalid exchange rate")
		}
	}
	return nil
}
func (b ChannelBusiness) Snapshot(name, alias string) (CostRule, error) {
	cfg, err := b.Settings()
	if err != nil {
		return CostRule{}, err
	}
	var rule CostRule
	for _, key := range []string{name, alias, ""} {
		for _, r := range cfg.Rules {
			if r.Model == key {
				rule = r
				break
			}
		}
		if rule.Mode != "" {
			break
		}
	}
	if rule.Mode == "" {
		for _, key := range []string{alias, name} {
			r, ok := purchaseRates()[fmt.Sprintf("%d:%s", b.ChannelID, key)]
			if !ok || (r.PerCall == nil) == (r.ReferenceFactor == nil) {
				continue
			}
			rule = CostRule{Mode: "factor", Factor: r.ReferenceFactor, Currency: "USD", Fixed: r.PerCall}
			if r.PerCall != nil {
				rule.Mode = "call"
			}
			break
		}
	}
	if rule.Mode == "official" || rule.Mode == "factor" {
		// A previous custom quote must never stand in for missing official prices.
		rule.Input, rule.Output, rule.Read, rule.Write = nil, nil, nil, nil
		for _, p := range GetPricing() {
			if p.ModelName == name {
				rule.Input = p.OfficialInputPrice
				rule.Output = p.OfficialOutputPrice
				rule.Read = p.OfficialCachePrice
				rule.Write = p.OfficialCreateCachePrice
				break
			}
		}
		rule.Currency = "USD"
		rule.FX = 1
	}
	return rule, nil
}
func (r CostRule) Cost(input, output, read, write int) *float64 {
	if input < 0 || output < 0 || read < 0 || write < 0 || read > input || write > input-read {
		return nil
	}
	var total float64
	switch r.Mode {
	case "call":
		if r.Fixed == nil {
			return nil
		}
		total = *r.Fixed
	case "official", "tokens", "factor":
		if input == 0 && output == 0 {
			return nil
		}
		for i, n := range []int{input - read - write, output, read, write} {
			if n == 0 {
				continue
			}
			price := []*float64{r.Input, r.Output, r.Read, r.Write}[i]
			if price == nil || *price < 0 {
				return nil
			}
			total += *price * float64(n) / 1e6
		}
		if r.Mode == "factor" {
			if r.Factor == nil || *r.Factor <= 0 {
				return nil
			}
			total *= *r.Factor
		}
	default:
		return nil
	}
	if r.Currency == "CNY" {
		if !(r.FX >= 0.000001 && r.FX <= 1e6) {
			return nil
		}
		total /= r.FX
	}
	if math.IsNaN(total) || math.IsInf(total, 0) || total < 0 {
		return nil
	}
	return &total
}

func (b *ChannelBusiness) record(tx *gorm.DB, c BusinessConfig, amount float64, kind, ref string) error {
	old := b.Amount
	b.Amount = amount
	b.Checked = common.GetTimestamp()
	if amount <= c.Stop {
		b.Paused = true
	} else if c.Resume {
		b.Paused = false
	}
	return tx.Create(&BalanceChange{ChannelID: b.ChannelID, At: b.Checked, Kind: kind, Delta: amount - old, Amount: amount, Ref: ref}).Error
}
func SaveBusiness(ch *Channel, c BusinessConfig, version int, credit *float64, reset bool) error {
	c.EffectiveAt = common.GetTimestamp()
	if c.SyncFailures == 0 {
		c.SyncFailures = 3
	}
	if err := c.Validate(ch); err != nil {
		return err
	}
	raw, err := common.Marshal(c)
	if err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		b, err := BusinessFor(lockForUpdate(tx), ch.Id)
		if err != nil {
			return err
		}
		if b.Version != version {
			return errors.New("configuration changed, refresh before saving")
		}
		old, err := b.Settings()
		if err != nil {
			return err
		}
		if c.Monitor != old.Monitor {
			b.Checked = 0
			b.Amount = 0
			b.Failures = 0
			b.Paused = false
		}
		b.Version++
		b.Config = string(raw)
		b.NextCheck = 0
		if reset {
			b.CoolUntil = 0
			b.Faults = 0
			b.LastFault = 0
			b.Paused = false
		}
		if credit != nil {
			if c.Monitor != "manual" || *credit < 0 || *credit > 1e9 {
				return errors.New("invalid credit")
			}
			if err = b.record(tx, c, b.Amount+*credit, "credit", fmt.Sprint(b.Version)); err != nil {
				return err
			}
		}
		if c.Monitor == "manual" && b.Checked == 0 {
			return errors.New("enter initial balance")
		}
		if c.Monitor != "" && b.Checked > 0 {
			if b.Amount <= c.Stop {
				b.Paused = true
			} else if c.Resume {
				b.Paused = false
			}
		}
		if version == 0 {
			return tx.Create(&b).Error
		}
		return tx.Save(&b).Error
	})
}

func SyncBalance(id, version int, value float64, failed bool) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		b, err := BusinessFor(lockForUpdate(tx), id)
		if err != nil {
			return err
		}
		if b.Version != version {
			return errors.New("balance settings changed during sync")
		}
		c, err := b.Settings()
		if err != nil || c.Monitor != "api" {
			return err
		}
		b.NextCheck = common.GetTimestamp() + int64(60*c.Minutes)
		if failed || math.IsInf(value, 0) || math.IsNaN(value) {
			b.Failures++
		} else {
			b.Failures = 0
			if err = b.record(tx, c, value, "sync", ""); err != nil {
				return err
			}
		}
		return tx.Save(&b).Error
	})
}
