package controller

import (
	"context"
	"errors"
	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
	"sync"
	"time"
)

var opsZone = time.FixedZone("UTC+8", 8*3600)
var opsReports sync.Map
var opsFlight singleflight.Group

type cachedOps struct {
	Until  time.Time
	Loaded time.Time
	Value  any
}

func opsRespond(c *gin.Context, key string, ttl time.Duration, load func(context.Context) (any, error)) {
	c.Header("Cache-Control", "private, no-store")
	manual := c.Query("refresh") == "1"
	value, err, _ := opsFlight.Do(key, func() (any, error) {
		now := time.Now()
		if v, ok := opsReports.Load(key); ok && now.Before(v.(cachedOps).Until) {
			// Reuse very recent results to coalesce rapid clicks across admin tabs.
			if !manual || now.Sub(v.(cachedOps).Loaded) < 3*time.Second {
				return v.(cachedOps).Value, nil
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		result, err := load(ctx)
		if err == nil {
			opsReports.Range(func(k, v any) bool {
				if now.After(v.(cachedOps).Until) {
					opsReports.CompareAndDelete(k, v)
				}
				return true
			})
			opsReports.Store(key, cachedOps{Until: now.Add(ttl), Loaded: now, Value: result})
		}
		return result, err
	})
	if err != nil {
		common.SysError("operations analytics: " + err.Error())
		common.ApiError(c, errors.New("analytics unavailable"))
		return
	}
	common.ApiSuccess(c, value)
}
func opsWindow(now time.Time, from, to string) (int64, int64, int64, int64, error) {
	start, e1 := time.ParseInLocation(time.DateOnly, from, opsZone)
	last, e2 := time.ParseInLocation(time.DateOnly, to, opsZone)
	if e1 != nil || e2 != nil || last.Before(start) || last.After(now) || start.Unix() < 0 || last.Sub(start) >= 90*24*time.Hour {
		return 0, 0, 0, 0, errors.New("invalid range (1-90 days, UTC+8)")
	}
	end := min(last.AddDate(0, 0, 1).Unix(), now.Unix()+1)
	step := int64(86400)
	if start.Equal(last) {
		step = 3600
	}
	// Compare matching local times even when today is incomplete.
	return start.Unix(), end, step, end - (last.Unix() - start.Unix() + 86400), nil
}
func OperationsSnapshot(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	start, end, step, prev, err := opsWindow(time.Now(), from, to)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	opsRespond(c, "period:"+from+to, 45*time.Second, func(ctx context.Context) (any, error) { return model.OperationsReport(ctx, start, end, step, prev) })
}
func OperationsGrowth(c *gin.Context) {
	now := time.Now().In(opsZone)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, opsZone)
	opsRespond(c, "growth:"+day.Format(time.DateOnly), 45*time.Second, func(ctx context.Context) (any, error) {
		if !common.LogConsumeEnabled {
			return nil, errors.New("consume logging disabled")
		}
		return model.OperationsUsers(ctx, day.Unix(), now.Unix()+1)
	})
}
func OperationsFunding(c *gin.Context) {
	opsRespond(c, "funding", 60*time.Second, func(ctx context.Context) (any, error) { return model.OperationsFunds(ctx, time.Now().Unix()+1) })
}
func OperationsLive(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	data := currentTraffic(c.Request.Context())
	if common.GetPerformanceMonitorConfig().Enabled {
		s := common.GetSystemStatus()
		data.System = &s
	}
	if db, err := model.DB.DB(); err == nil {
		stats := db.Stats()
		data.InUse = stats.InUse
		data.MaxOpen = stats.MaxOpenConnections
	}
	common.ApiSuccess(c, data)
}
