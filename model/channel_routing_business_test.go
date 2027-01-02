package model

import (
	"github.com/0uiYu/api-project/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func TestWeightedRoutingAndFallback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	raw.SetMaxOpenConns(1)
	oldDB, oldCache, groups, ids := DB, common.MemoryCacheEnabled, group2model2channels, channelsIDM
	restore := EnableChannelBusiness()
	t.Cleanup(func() {
		restore()
		DB, common.MemoryCacheEnabled, group2model2channels, channelsIDM = oldDB, oldCache, groups, ids
		raw.Close()
	})
	DB = db
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}, &ChannelBusiness{}))
	channelsIDM = map[int]*Channel{}
	group2model2channels = map[string]map[string][]int{"default": {"test": {1, 2, 3}}}
	for index, weight := range []uint{60, 40, 100} {
		id := index + 1
		priority := int64(10)
		if id == 3 {
			priority = 5
		}
		ch := &Channel{Id: id, Status: 1, Weight: &weight, Priority: &priority, Group: "default", Models: "test"}
		require.NoError(t, db.Create(ch).Error)
		channelsIDM[id] = ch
		require.NoError(t, db.Create(&Ability{ChannelId: id, Group: "default", Model: "test", Enabled: true, Priority: &priority, Weight: weight}).Error)
	}
	for _, cache := range []bool{false, true} {
		common.MemoryCacheEnabled = cache
		var counters [4]int
		for range 5000 {
			ch, err := SelectAvailableChannel(nil, "default", "test", 0, nil)
			require.NoError(t, err)
			require.NotNil(t, ch)
			counters[ch.Id]++
		}
		t.Logf("cache=%t distribution=%v", cache, counters)
		require.InDelta(t, 3000, counters[1], 200)
		require.Zero(t, counters[3])
		for n, used := range [][]string{{"1"}, {"1", "2"}, {"1", "2", "3"}} {
			ch, err := SelectAvailableChannel(used, "default", "test", len(used), nil)
			require.NoError(t, err)
			if n == 2 {
				require.Nil(t, ch)
			} else {
				require.NotNil(t, ch)
				require.Equal(t, n+2, ch.Id)
			}
		}
	}
}
