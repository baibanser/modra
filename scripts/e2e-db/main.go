// 重建 E2E 专用数据库（modra_e2e）：删除重建 → 迁移 → 写入初始种子（admin / Admin@123456）。
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
	"github.com/jackc/pgx/v5"
)

var dbNameRe = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	adminDSN := envOr("E2E_ADMIN_DSN", "postgres://root@localhost:5432/postgres?sslmode=disable")
	targetDSN := envOr("E2E_DSN", "postgres://root@localhost:5432/modra_e2e?sslmode=disable")
	u, err := url.Parse(targetDSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "解析 E2E_DSN 失败:", err)
		os.Exit(1)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if !strings.HasSuffix(dbName, "_e2e") || !dbNameRe.MatchString(dbName) {
		fmt.Fprintln(os.Stderr, "为防止误删，E2E_DSN 的库名必须以 _e2e 结尾且仅含字母数字下划线:", dbName)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接管理库失败（请确认本机 PostgreSQL 已启动并设置 E2E_ADMIN_DSN）:", err)
		os.Exit(1)
	}
	if _, err := conn.Exec(ctx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`); err != nil {
		fmt.Fprintln(os.Stderr, "删除旧 E2E 库失败:", err)
		os.Exit(1)
	}
	if _, err := conn.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		fmt.Fprintln(os.Stderr, "创建 E2E 库失败:", err)
		os.Exit(1)
	}
	_ = conn.Close(ctx)

	pool, err := database.Open(ctx, database.Options{DSN: targetDSN})
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接 E2E 库失败:", err)
		os.Exit(1)
	}
	db := database.New(pool)
	defer db.Close()
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		fmt.Fprintln(os.Stderr, "E2E 库迁移失败:", err)
		os.Exit(1)
	}
	pw := password.Default(nil)
	res, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Admin@123456", HashPassword: pw.Hash})
	if err != nil {
		fmt.Fprintln(os.Stderr, "E2E 种子失败:", err)
		os.Exit(1)
	}
	fmt.Printf("E2E 数据库已重建：%s（规则 %d，角色组 %d，配置 %d，分类 %d；管理员 admin / Admin@123456）\n",
		dbName, res.Rules, res.Groups, res.Configs, res.Categories)
}
