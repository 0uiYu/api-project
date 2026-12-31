package controller

import (
	"context"
	"github.com/0uiYu/api-project/common"
	"github.com/go-redis/redis/v8"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type trafficBucket struct {
	Second                                 int64
	Calls, Failures, Output, Wait, Streams int64
}
type trafficView struct {
	Concurrent, Online, Calls, Failures, Output, Wait, Streams int64
	History                                                    [60]int64
	Cluster                                                    bool
	System                                                     *common.SystemStatus
	InUse, MaxOpen                                             int
}

var inflight atomic.Int64
var traffic = struct {
	sync.Mutex
	buckets [360]trafficBucket
	users   map[int]int64
}{users: make(map[int]int64)}

func observeTraffic(user int, failed bool, output, wait int64) {
	now := time.Now().Unix()
	traffic.Lock()
	defer traffic.Unlock()
	b := &traffic.buckets[now%360]
	if b.Second != now {
		*b = trafficBucket{Second: now}
	}
	b.Calls++
	if failed {
		b.Failures++
	}
	b.Output += max(0, output)
	if wait >= 0 {
		b.Wait += wait
		b.Streams++
	}
	if user > 0 {
		traffic.users[user] = now
	}
}
func trafficSample(now int64, export bool) (trafficView, []*redis.Z) {
	v := trafficView{Concurrent: inflight.Load()}
	var users []*redis.Z
	traffic.Lock()
	defer traffic.Unlock()
	for id, ts := range traffic.users {
		if ts <= now-300 {
			delete(traffic.users, id)
			continue
		}
		v.Online++
		if export && ts >= now-10 {
			users = append(users, &redis.Z{Score: float64(ts), Member: strconv.Itoa(id)})
		}
	}
	var diff [61]int64
	for _, b := range traffic.buckets {
		age := now - b.Second
		if age < 0 || b.Calls == 0 {
			continue
		}
		if age < 60 {
			v.Calls += b.Calls
			v.Failures += b.Failures
			v.Output += b.Output
			v.Wait += b.Wait
			v.Streams += b.Streams
		}
		// Each completed request contributes to up to twelve rolling 60s samples.
		j := 59 - age/5
		if j >= 0 {
			diff[j+1] -= b.Calls
			diff[max(0, j-11)] += b.Calls
		}
	}
	var running int64
	for i := range v.History {
		running += diff[i]
		v.History[i] = running
	}
	return v, users
}

const livePrefix = "ops:relay:v1:"

func StartOperationsSampling() {
	host, _ := os.Hostname()
	key := livePrefix + host + ":" + strconv.Itoa(os.Getpid())
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for tick := range ticker.C {
		enabled := common.RedisEnabled && common.RDB != nil
		now := tick.Unix()
		sample, users := trafficSample(now, enabled)
		if !enabled {
			continue
		}
		body, err := common.Marshal(sample)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pipe := common.RDB.Pipeline()
		pipe.Set(ctx, key, body, 16*time.Second)
		pipe.ZAdd(ctx, livePrefix+"nodes", &redis.Z{Score: float64(now), Member: key})
		pipe.ZRemRangeByScore(ctx, livePrefix+"nodes", "-inf", strconv.FormatInt(now-16, 10))
		if len(users) > 0 {
			pipe.ZAdd(ctx, livePrefix+"users", users...)
		}
		pipe.ZRemRangeByScore(ctx, livePrefix+"users", "-inf", strconv.FormatInt(now-300, 10))
		pipe.Expire(ctx, livePrefix+"users", 6*time.Minute)
		_, _ = pipe.Exec(ctx)
		cancel()
	}
}
func currentTraffic(parent context.Context) trafficView {
	now := time.Now().Unix()
	local, _ := trafficSample(now, false)
	if !common.RedisEnabled || common.RDB == nil {
		return local
	}
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	nodes, err := common.RDB.ZRangeByScore(ctx, livePrefix+"nodes", &redis.ZRangeBy{Min: strconv.FormatInt(now-15, 10), Max: "+inf"}).Result()
	if err != nil || len(nodes) == 0 {
		return local
	}
	items, err := common.RDB.MGet(ctx, nodes...).Result()
	if err != nil {
		return local
	}
	online, err := common.RDB.ZCount(ctx, livePrefix+"users", strconv.FormatInt(now-299, 10), "+inf").Result()
	if err != nil {
		return local
	}
	v := trafficView{Cluster: true, Online: online}
	for _, item := range items {
		var node trafficView
		raw, ok := item.(string)
		if !ok || common.UnmarshalJsonStr(raw, &node) != nil {
			return local
		}
		v.Concurrent += node.Concurrent
		v.Calls += node.Calls
		v.Failures += node.Failures
		v.Streams += node.Streams
		v.Wait += node.Wait
		v.Output += node.Output
		for i, n := range node.History {
			v.History[i] += n
		}
	}
	return v
}
