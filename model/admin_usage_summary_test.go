package model

import (
	"math"
	"testing"

	"github.com/0uiYu/api-project/common"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAdminUsageInclusiveTokens(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := DB, LOG_DB
	DB, LOG_DB = db, db
	t.Cleanup(func() { DB, LOG_DB = oldDB, oldLog; raw, _ := db.DB(); raw.Close() })
	if err := db.AutoMigrate(&User{}, &TopUp{}, &Log{}); err != nil {
		t.Fatal(err)
	}
	amount := 0.01
	if err := db.Create(&Log{Type: LogTypeConsume, CreatedAt: 1, PromptTokens: 36697, InputTokens: 311897, CacheReadTokens: 275200, OutputTokens: 624, CompletionTokens: 624, Quota: 8046, PurchaseUSD: &amount}).Error; err != nil {
		t.Fatal(err)
	}
	s, err := GetAdminUsageSummary(0, 86400)
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalTokens != 312521 {
		t.Fatalf("unexpected s.TotalTokens %v", s.TotalTokens)
	}
	if math.Abs((217.02847)-(s.TokensPerMinute)) > 0.00001 {
		t.Fatalf("got %v want %v", s.TokensPerMinute, 217.02847)
	}
	revenue := 8046 / common.QuotaPerUnit
	if s.GrossProfitUSD == nil || s.GrossMargin == nil {
		t.Fatal("expected full cost coverage")
	}
	if math.Abs((revenue-amount)-(*s.GrossProfitUSD)) > 1e-9 {
		t.Fatalf("got %v want %v", *s.GrossProfitUSD, revenue-amount)
	}
	if math.Abs(((revenue-amount)/revenue)-(*s.GrossMargin)) > 1e-9 {
		t.Fatalf("got %v want %v", *s.GrossMargin, (revenue-amount)/revenue)
	}
	if err := db.Create(&Log{Type: LogTypeConsume, CreatedAt: 2, PromptTokens: 20, CompletionTokens: 3}).Error; err != nil {
		t.Fatal(err)
	}
	s, err = GetAdminUsageSummary(0, 86400)
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalTokens != 312544 {
		t.Fatalf("unexpected s.TotalTokens %v", s.TotalTokens)
	}
	if s.PurchaseCount != 1 {
		t.Fatalf("unexpected s.PurchaseCount %v", s.PurchaseCount)
	}
	if s.PurchaseUSD != nil {
		t.Fatal("partial costs must be unavailable")
	}
	if s.GrossProfitUSD != nil {
		t.Fatal("partial costs must be unavailable")
	}
	if s.GrossMargin != nil {
		t.Fatal("partial costs must be unavailable")
	}
}
