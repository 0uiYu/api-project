package controller

import (
	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/service"
	"github.com/gin-gonic/gin"
)

func GetAdminOverviewLive(c *gin.Context) {
	data, err := service.GetAdminOverviewLive()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func GetAdminOverviewSummary(c *gin.Context) {
	rangeKey := c.DefaultQuery("range", "7d")
	if rangeKey != "7d" && rangeKey != "30d" {
		common.ApiErrorMsg(c, "invalid range")
		return
	}
	data, err := service.GetAdminOverviewSummary(rangeKey)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}
