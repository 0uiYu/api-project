package model

import (
	"context"
	"errors"
	"fmt"
	"github.com/0uiYu/api-project/common"
	"gorm.io/gorm"
	"sync"
	"time"
)

var channelSlots = struct {
	sync.Mutex
	counts map[int]int
}{counts: map[int]int{}}
var ErrCapacity = errors.New("channel temporarily unavailable")

// Each lease expires independently after a process failure.
const takeSlot = `redis.call('zremrangebyscore',KEYS[1],'-inf',ARGV[1])
if redis.call('zcard',KEYS[1]) >= tonumber(ARGV[2]) then return 0 end
redis.call('zadd',KEYS[1],ARGV[3],ARGV[4])
redis.call('expire',KEYS[1],7300)
return 1`

func AcquireChannel(id int, ref string) (func(), error) {
	noop := func() {}
	if !BusinessActive() {
		return noop, nil
	}
	b, err := BusinessFor(DB, id)
	if err != nil {
		return noop, err
	}
	if b.Paused || b.CoolUntil > common.GetTimestamp() {
		return noop, ErrCapacity
	}
	cfg, err := b.Settings()
	if err != nil {
		return noop, err
	}
	if b.CoolUntil != 0 {
		// Permit one trial request after cooldown, even across gateway nodes.
		probe := DB.Model(&ChannelBusiness{}).
			Where("channel_id = ? AND cool_until = ? AND paused = ?", id, b.CoolUntil, false).
			Update("cool_until", common.GetTimestamp()+int64(cfg.Cooldown))
		if probe.Error != nil {
			return noop, probe.Error
		}
		if probe.RowsAffected != 1 {
			return noop, ErrCapacity
		}
	}
	if cfg.Capacity == 0 {
		return noop, nil
	}
	if common.RedisEnabled {
		key := fmt.Sprintf("channel:leases:%d", id)
		now := common.GetTimestamp()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		n, e := common.RDB.Eval(ctx, takeSlot, []string{key}, now, cfg.Capacity, now+7200, ref).Int()
		if e != nil || n == 0 {
			return noop, ErrCapacity
		}
		return func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if common.RDB.ZRem(ctx, key, ref).Err() != nil {
				common.SysError("channel slot release failed")
			}
		}, nil
	}
	channelSlots.Lock()
	defer channelSlots.Unlock()
	if channelSlots.counts[id] >= cfg.Capacity {
		return noop, ErrCapacity
	}
	channelSlots.counts[id]++
	return func() { channelSlots.Lock(); channelSlots.counts[id]--; channelSlots.Unlock() }, nil
}
func ChannelHealth(id, status int) {
	if !BusinessActive() {
		return
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		b, e := BusinessFor(lockForUpdate(tx), id)
		if e != nil || b.Version == 0 {
			return e
		}
		c, e := b.Settings()
		if e != nil {
			return e
		}
		if status == 402 && c.Monitor != "" {
			b.Paused = true
			b.NextCheck = 0
			b.LastFault = status
		} else if status == 429 || status >= 500 || status == 0 {
			b.Faults++
			b.LastFault = status
			if status == 429 || b.Faults >= c.Failures {
				b.CoolUntil = common.GetTimestamp() + int64(c.Cooldown)
			}
		} else if status >= 200 && status < 300 && b.Faults > 0 {
			b.Faults = 0
			b.LastFault = 0
			b.CoolUntil = 0
		} else {
			return nil
		}
		return tx.Save(&b).Error
	}); err != nil {
		common.SysError("channel health: " + err.Error())
	}
}
