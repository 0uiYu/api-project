package operations_test

import (
	"context"
	"github.com/0uiYu/api-project/common"
	"github.com/0uiYu/api-project/model"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"os"
	"testing"
)

func TestOperationsSummary(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector = sqlite.Open(":memory:")
			if dialect == "mysql" {
				dsn := os.Getenv("OPS_TEMP_MYSQL_DSN")
				if dsn == "" {
					t.Skip("isolated MySQL not available")
				}
				driver = mysql.Open(dsn)
			}
			if dialect == "postgres" {
				dsn := os.Getenv("OPS_TEMP_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("isolated PostgreSQL not available")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "ops_test_"}})
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			oldDB, oldLogs := model.DB, model.LOG_DB
			model.DB, model.LOG_DB = db, db
			defer func() { model.DB, model.LOG_DB = oldDB, oldLogs }()
			var version string
			query := "select version()"
			if dialect == "sqlite" {
				query = "select sqlite_version()"
			}
			if err := db.Raw(query).Row().Scan(&version); err != nil {
				t.Fatal(err)
			}
			t.Log(version)
			for range 2 {
				if err := db.AutoMigrate(&model.Log{}, &model.User{}, &model.Channel{}, &model.TopUp{}, &model.Task{}); err != nil {
					t.Fatal(err)
				}
			}
			const day = int64(1767225600)
			for i := 1; i <= 2; i++ {
				if err := db.Create(&model.User{Id: i, AffCode: []string{"", "code1", "code2"}[i], Username: []string{"", "one", "two"}[i], CreatedAt: day}).Error; err != nil {
					t.Fatal(err)
				}
			}
			for i, ts := range []int64{day - 1, day, day + 1, day + 2, day + 3600} {
				if err := db.Create(&model.TopUp{UserId: 1 + i/2, TradeNo: []string{"a", "b", "c", "d", "e"}[i], Status: common.TopUpStatusSuccess, CompleteTime: ts, CreditedQuota: 100}).Error; err != nil {
					t.Fatal(err)
				}
			}
			price := 1.25
			if err := db.Create(&model.Log{Type: model.LogTypeConsume, UserId: 1, ChannelId: 2, CreatedAt: day, ModelName: "test", Quota: 150, PurchaseUSD: &price}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.Log{Type: model.LogTypeError, UserId: 2, ChannelId: 2, CreatedAt: day + 1200}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.Log{Type: model.LogTypeConsume, UserId: 2, CreatedAt: day + 3600}).Error; err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			r, err := model.OperationsReport(ctx, day, day+3600, 1200, day-86400+3600)
			if err != nil {
				t.Fatal(err)
			}
			if r.Current.Credit != 300 {
				t.Errorf("r.Current.Credit: got %v, want 300", r.Current.Credit)
			}
			if r.Current.Calls != 1 {
				t.Errorf("r.Current.Calls: got %v, want 1", r.Current.Calls)
			}
			if r.Trend[1].Failures != 1 {
				t.Errorf("r.Trend[1].Failures: got %v, want 1", r.Trend[1].Failures)
			}
			if r.Trend[0].Quota != 150 {
				t.Errorf("r.Trend[0].Quota: got %v, want 150", r.Trend[0].Quota)
			}
			if r.Models[0].Purchase != 1.25 {
				t.Errorf("r.Models[0].Purchase: got %v, want 1.25", r.Models[0].Purchase)
			}
			if r.Channels[0].Purchased != 1 {
				t.Errorf("r.Channels[0].Purchased: got %v, want 1", r.Channels[0].Purchased)
			}
			if len(r.Customers) == 0 || r.Customers[0].Label != "one" {
				t.Fatal(r.Customers)
			}
			g, err := model.OperationsUsers(ctx, day, day+3600)
			if err != nil {
				t.Fatal(err)
			}
			if g.Today != (model.GrowthPeriod{NewUsers: 2, Active: 1, First: 1, Repeat: 1}) {
				t.Fatal(g.Today)
			}
			if g.Paid != 1 {
				t.Errorf("g.Paid: got %v, want 1", g.Paid)
			}
			f, err := model.OperationsFunds(ctx, day+3600)
			if err != nil {
				t.Fatal(err)
			}
			if f.Week.Purchase != 1.25 {
				t.Errorf("f.Week.Purchase: got %v, want 1.25", f.Week.Purchase)
			}
		})
	}
}
