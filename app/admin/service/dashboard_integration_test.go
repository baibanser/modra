//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/baibanser/modra/app/admin/service"
)

func TestDashboardData(t *testing.T) {
	ctx := context.Background()
	db, _ := newAuthEnv(t, 10)
	svc := service.NewDashboardService(db)
	d, err := svc.Data(ctx)
	if err != nil {
		t.Fatalf("仪表盘数据失败: %v", err)
	}
	if d.TotalUser != 1 || d.TotalAdmin != 1 || d.TotalCategory != 13 {
		t.Fatalf("统计卡片异常: users=%d admin=%d category=%d", d.TotalUser, d.TotalAdmin, d.TotalCategory)
	}
	if d.TodaySignup < 1 || d.TodayLogin != 0 {
		t.Fatalf("今日统计异常: signup=%d login=%d", d.TodaySignup, d.TodayLogin)
	}
	if len(d.Column) != 7 || len(d.UserData) != 7 {
		t.Fatalf("趋势数组长度异常: %v / %v", d.Column, d.UserData)
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	if today := time.Now().In(loc).Format("2006-01-02"); d.Column[6] != today {
		t.Fatalf("趋势最后一天应为今天: got %s want %s", d.Column[6], today)
	}
	sum := int64(0)
	for _, n := range d.UserData {
		sum += n
	}
	if sum < 1 {
		t.Fatalf("7 日注册趋势和应 >= 1: %v", d.UserData)
	}
	if d.DBTableNums <= 0 || d.DBSize <= 0 || d.GoVersion == "" || d.ServerTime == "" {
		t.Fatalf("系统信息异常: %+v", d)
	}
}
