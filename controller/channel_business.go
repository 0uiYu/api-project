package controller

import (
	"errors"
	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

func ChannelBusiness(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid channel"))
		return
	}
	ch, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if c.Param("attempt") != "" {
		aid, e := strconv.ParseInt(c.Param("attempt"), 10, 64)
		var review struct {
			Amount  *float64
			Resolve bool
		}
		if e != nil || common.DecodeJson(c.Request.Body, &review) != nil || review.Amount == nil {
			common.ApiError(c, errors.New("amount required"))
			return
		}
		if e = model.ReviewAttempt(id, aid, *review.Amount, c.GetInt("id"), review.Resolve); e != nil {
			common.ApiError(c, e)
			return
		}
		common.ApiSuccess(c, true)
		return
	}
	if c.Request.Method == "PUT" {
		var req struct {
			Config  model.BusinessConfig
			Version int
			Credit  *float64
			Reset   bool
		}
		if err = common.DecodeJson(c.Request.Body, &req); err == nil {
			err = model.SaveBusiness(ch, req.Config, req.Version, req.Credit, req.Reset)
		}
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	b, err := model.BusinessFor(model.DB, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cfg, err := b.Settings()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if c.Request.Method == "POST" {
		if cfg.Monitor != "api" {
			common.ApiError(c, errors.New("enable balance sync first"))
			return
		}
		if err = pollBalance(ch, b.Version); err != nil {
			common.ApiError(c, err)
			return
		}
		b, err = model.BusinessFor(model.DB, id)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	var changes []model.BalanceChange
	if err = model.DB.Where("channel_id = ?", id).Order("id DESC").Limit(15).Find(&changes).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var attempts []model.UpstreamRequestAttempt
	query := model.DB.Where("channel_id=?", id).Order("id DESC").Limit(50)
	if ref := c.Query("request"); ref != "" {
		matching := model.DB.Model(&model.UpstreamRequestAttempt{}).Select("request_id").Where("channel_id=? AND request_id=?", id, ref)
		query = model.DB.Where("request_id IN (?)", matching).Order("attempt ASC")
	}
	if err = query.Find(&attempts).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var summary struct {
		Calls, Covered, Success        int64
		Spend, Revenue, Retry, Latency float64
	}
	// Charge the retry overhead to the superseded attempt, not the final provider.
	if err = model.DB.Table("upstream_request_attempts AS a").
		Where("a.channel_id=? AND a.created>=?", id, common.GetTimestamp()-86400).
		Select(`count(*) as calls,
			count(case when a.state <> 'disputed' then a.cost end) as covered,
			coalesce(sum(a.cost),0) as spend, coalesce(sum(a.charge),0) as revenue,
			coalesce(sum(case when exists (select 1 from upstream_request_attempts as later
				where later.request_id=a.request_id and later.attempt>a.attempt) then a.cost else 0 end),0) as retry,
			coalesce(avg(a.latency),0) as latency,
			coalesce(sum(case when a.status between 200 and 299 then 1 else 0 end),0) as success`).
		Scan(&summary).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	summary.Revenue /= common.QuotaPerUnit
	b.Config = ""
	common.ApiSuccess(c, gin.H{"attempts": attempts, "summary": summary, "settings": cfg, "state": b, "history": changes})
}
func pollBalance(ch *model.Channel, v int) error {
	if ch.ChannelInfo.IsMultiKey || ch.Status != common.ChannelStatusEnabled {
		return errors.New("inactive or multi-key channel")
	}
	result, err := updateChannelBalance(ch)
	failed := err != nil || result.RawResponse != ""
	if e := model.SyncBalance(ch.Id, v, result.Balance, failed); e != nil {
		return e
	}
	if failed {
		return errors.New("balance unavailable")
	}
	return nil
}
func MonitorChannels() {
	for {
		now := common.GetTimestamp()
		var rows []model.ChannelBusiness
		if err := model.DB.Where("next_check <= ?", now).Order("next_check").Limit(100).Find(&rows).Error; err != nil {
			common.SysError(err.Error())
		}
		for _, b := range rows {
			cfg, err := b.Settings()
			if err != nil {
				continue
			}
			next := now + 300
			if cfg.Monitor != "api" {
				next = now + 86400
			}
			r := model.DB.Model(&model.ChannelBusiness{}).Where("channel_id=? AND version=? AND next_check=?", b.ChannelID, b.Version, b.NextCheck).Update("next_check", next)
			if r.Error != nil || r.RowsAffected != 1 || cfg.Monitor != "api" {
				continue
			}
			ch, err := model.GetChannelById(b.ChannelID, true)
			if err == nil {
				if err = pollBalance(ch, b.Version); err != nil {
					common.SysLog("channel balance unavailable: " + strconv.Itoa(b.ChannelID))
				}
			}
		}
		time.Sleep(30 * time.Second)
	}
}
