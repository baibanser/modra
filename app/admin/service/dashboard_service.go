package service

import (
	"context"
	"runtime"
	"time"

	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// DashboardService 仪表盘统计与趋势。
type DashboardService struct {
	db *database.DB
}

// NewDashboardService 构造仪表盘服务。
func NewDashboardService(db *database.DB) *DashboardService {
	return &DashboardService{db: db}
}

// DashboardData 仪表盘响应数据。
type DashboardData struct {
	TotalUser      int64    `json:"totaluser"`
	TotalAdmin     int64    `json:"totaladmin"`
	TotalCategory  int64    `json:"totalcategory"`
	AttachmentNums int64    `json:"attachmentnums"`
	AttachmentSize int64    `json:"attachmentsize"`
	TodaySignup    int64    `json:"todayusersignup"`
	TodayLogin     int64    `json:"todayuserlogin"`
	SevenDAU       int64    `json:"sevendau"`
	ThirtyDAU      int64    `json:"thirtydau"`
	ThreeDNU       int64    `json:"threednu"`
	SevenDNU       int64    `json:"sevendnu"`
	DBTableNums    int64    `json:"dbtablenums"`
	DBSize         int64    `json:"dbsize"`
	Column         []string `json:"column"`
	UserData       []int64  `json:"userdata"`
	GoVersion      string   `json:"go_version"`
	ServerTime     string   `json:"server_time"`
}

func dashLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

func (s *DashboardService) count(ctx context.Context, sql string, args ...any) (int64, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}

// Data 汇总统计卡片、最近 7 天注册趋势与系统信息（自然日按 Asia/Shanghai）。
// 统计合并为 1 条 SQL，趋势合并为 1 条 SQL，并避免前一条结果集未关闭时再查第二条。
func (s *DashboardService) Data(ctx context.Context) (*DashboardData, error) {
	loc := dashLoc()
	now := time.Now().In(loc)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	start7 := now.AddDate(0, 0, -7)
	start30 := now.AddDate(0, 0, -30)
	start3 := now.AddDate(0, 0, -3)

	out := &DashboardData{Column: make([]string, 0, 7), UserData: make([]int64, 0, 7)}
	var totalUser, totalAdmin, totalCategory, attachmentNums, attachmentSize int64
	var todaySignup, todayLogin, sevenDAU, thirtyDAU, threeDNU, sevenDNU int64
	var dbTableNums, dbSize int64
	rows, err := s.db.Query(ctx, `SELECT
		(SELECT count(*)::bigint FROM "users"),
		(SELECT count(*)::bigint FROM "admin"),
		(SELECT count(*)::bigint FROM "category"),
		(SELECT count(*)::bigint FROM "attachment"),
		(SELECT COALESCE(SUM("filesize"),0)::bigint FROM "attachment"),
		(SELECT count(*)::bigint FROM "users" WHERE "jointime">=$1 AND "jointime"<$2),
		(SELECT count(*)::bigint FROM "users" WHERE "logintime">=$1 AND "logintime"<$2),
		(SELECT count(*)::bigint FROM "users" WHERE "jointime">=$3 OR "logintime">=$3 OR "prevtime">=$3),
		(SELECT count(*)::bigint FROM "users" WHERE "jointime">=$4 OR "logintime">=$4 OR "prevtime">=$4),
		(SELECT count(*)::bigint FROM "users" WHERE "jointime">=$5),
		(SELECT count(*)::bigint FROM "users" WHERE "jointime">=$3),
		(SELECT count(*)::bigint FROM information_schema.tables WHERE table_schema=current_schema()),
		(SELECT pg_database_size(current_database())::bigint)`,
		dayStart, dayEnd, start7, start30, start3)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计仪表盘数据失败")
	}
	if rows.Next() {
		if err := rows.Scan(&totalUser, &totalAdmin, &totalCategory, &attachmentNums, &attachmentSize,
			&todaySignup, &todayLogin, &sevenDAU, &thirtyDAU, &threeDNU, &sevenDNU, &dbTableNums, &dbSize); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取仪表盘统计失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取仪表盘统计失败")
	}
	out.TotalUser, out.TotalAdmin, out.TotalCategory = totalUser, totalAdmin, totalCategory
	out.AttachmentNums, out.AttachmentSize = attachmentNums, attachmentSize
	out.TodaySignup, out.TodayLogin = todaySignup, todayLogin
	out.SevenDAU, out.ThirtyDAU = sevenDAU, thirtyDAU
	out.ThreeDNU, out.SevenDNU = threeDNU, sevenDNU
	out.DBTableNums, out.DBSize = dbTableNums, dbSize

	trendRows, err := s.db.Query(ctx, `WITH days AS (
		SELECT (generate_series($1::date, $2::date, interval '1 day'))::date AS day
	)
	SELECT to_char(days.day,'YYYY-MM-DD'), count(u."id")::bigint
	FROM days
	LEFT JOIN "users" u ON u."jointime" >= (days.day::timestamp AT TIME ZONE 'Asia/Shanghai')
		AND u."jointime" < ((days.day + 1)::timestamp AT TIME ZONE 'Asia/Shanghai')
	GROUP BY days.day ORDER BY days.day`,
		dayStart.AddDate(0, 0, -6).Format("2006-01-02"), dayStart.Format("2006-01-02"))
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计注册趋势失败")
	}
	defer trendRows.Close()
	for trendRows.Next() {
		var day string
		var n int64
		if err := trendRows.Scan(&day, &n); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取注册趋势失败")
		}
		out.Column = append(out.Column, day)
		out.UserData = append(out.UserData, n)
	}
	if err := trendRows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取注册趋势失败")
	}
	out.GoVersion = runtime.Version()
	out.ServerTime = now.Format("2006-01-02 15:04:05")
	return out, nil
}
