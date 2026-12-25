package model

import "github.com/0uiYu/api-project/common"

type AdminOverviewLogAggregate struct {
	PromptTokens     float64
	CompletionTokens float64
	Quota            float64
	Calls            int64
}

type AdminOverviewModelUsage struct {
	ModelName string
	Tokens    float64
	Quota     float64
	Calls     int64
}

type AdminOverviewTopUpAggregate struct {
	Money  float64
	Orders int64
}

type AdminOverviewTopUpPoint struct {
	Money        float64
	CompleteTime int64
}

type AdminOverviewChannelUsage struct {
	ChannelId int
	Calls     float64
	Failures  float64
}

const adminOverviewTopUpTimeExpr = "COALESCE(NULLIF(complete_time, 0), create_time)"

func SumAdminOverviewLogs(start, end int64) (AdminOverviewLogAggregate, error) {
	var row AdminOverviewLogAggregate
	err := LOG_DB.Model(&Log{}).
		Select("COALESCE(SUM(prompt_tokens), 0) AS prompt_tokens, COALESCE(SUM(completion_tokens), 0) AS completion_tokens, COALESCE(SUM(quota), 0) AS quota, COUNT(*) AS calls").
		Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, start, end).
		Scan(&row).Error
	return row, err
}

func GetAdminOverviewModelUsage(start, end int64) ([]AdminOverviewModelUsage, error) {
	var rows []AdminOverviewModelUsage
	err := LOG_DB.Model(&Log{}).
		Select("model_name, COALESCE(SUM(prompt_tokens + completion_tokens), 0) AS tokens, COALESCE(SUM(quota), 0) AS quota, COUNT(*) AS calls").
		Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, start, end).
		Group("model_name").
		Scan(&rows).Error
	return rows, err
}

func SumAdminOverviewTopUps(start, end int64) (AdminOverviewTopUpAggregate, error) {
	var row AdminOverviewTopUpAggregate
	err := DB.Model(&TopUp{}).
		Select("COALESCE(SUM(money), 0) AS money, COUNT(*) AS orders").
		Where("status = ? AND "+adminOverviewTopUpTimeExpr+" >= ? AND "+adminOverviewTopUpTimeExpr+" < ?", common.TopUpStatusSuccess, start, end).
		Scan(&row).Error
	return row, err
}

func GetAdminOverviewTopUpsBetween(start, end int64) ([]AdminOverviewTopUpPoint, error) {
	var rows []AdminOverviewTopUpPoint
	err := DB.Model(&TopUp{}).
		Select("money, "+adminOverviewTopUpTimeExpr+" AS complete_time").
		Where("status = ? AND "+adminOverviewTopUpTimeExpr+" >= ? AND "+adminOverviewTopUpTimeExpr+" < ?", common.TopUpStatusSuccess, start, end).
		Scan(&rows).Error
	return rows, err
}

func CountUsersTotal() (int64, error) {
	var count int64
	err := DB.Model(&User{}).Count(&count).Error
	return count, err
}

func CountUsersBetween(start, end int64) (int64, error) {
	var count int64
	err := DB.Model(&User{}).
		Where("created_at >= ? AND created_at < ?", start, end).
		Count(&count).Error
	return count, err
}

func GetUserCreatedTimesBetween(start, end int64) ([]int64, error) {
	var times []int64
	err := DB.Model(&User{}).
		Where("created_at >= ? AND created_at < ?", start, end).
		Pluck("created_at", &times).Error
	return times, err
}

func GetAdminOverviewChannelUsage(since, until int64) ([]AdminOverviewChannelUsage, error) {
	var rows []AdminOverviewChannelUsage
	err := LOG_DB.Model(&Log{}).
		Select("channel_id, SUM(CASE WHEN type = ? THEN 1 ELSE 0 END) AS calls, SUM(CASE WHEN type = ? THEN 1 ELSE 0 END) AS failures", LogTypeConsume, LogTypeError).
		Where("channel_id > 0 AND type IN ? AND created_at >= ? AND created_at < ?", []int{LogTypeConsume, LogTypeError}, since, until).
		Group("channel_id").
		Scan(&rows).Error
	return rows, err
}

func GetChannelNamesByIds(ids []int) (map[int]string, error) {
	names := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	var channels []Channel
	if err := DB.Select("id", "name").Where("id IN ?", ids).Find(&channels).Error; err != nil {
		return nil, err
	}
	for _, channel := range channels {
		names[channel.Id] = channel.Name
	}
	return names, nil
}
