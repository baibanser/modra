// 性能基线工具：
//
//	go run ./scripts/loadtest -mode seed   # 重建 modra_perf 库并生成 10 万会员 + 10 万日志
//	go run ./scripts/loadtest -mode run    # 对已启动的 modra_perf 服务做列表/登录压测
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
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

func seed(adminDSN, targetDSN string) {
	u, err := url.Parse(targetDSN)
	if err != nil {
		panic(err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if !strings.HasSuffix(dbName, "_perf") || !dbNameRe.MatchString(dbName) {
		fmt.Fprintln(os.Stderr, "为防止误删，性能库名必须以 _perf 结尾:", dbName)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接管理库失败:", err)
		os.Exit(1)
	}
	_, _ = conn.Exec(ctx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
	if _, err := conn.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		fmt.Fprintln(os.Stderr, "创建性能库失败:", err)
		os.Exit(1)
	}
	_ = conn.Close(ctx)
	pool, err := database.Open(ctx, database.Options{DSN: targetDSN})
	if err != nil {
		panic(err)
	}
	db := database.New(pool)
	defer db.Close()
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		panic(err)
	}
	pw := password.Default(nil)
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Admin@123456", HashPassword: pw.Hash}); err != nil {
		panic(err)
	}
	start := time.Now()
	if _, err := db.Exec(ctx, `INSERT INTO "users"
		("group_id","username","nickname","email","mobile","money","score","status","logintime","jointime","createtime","updatetime")
		SELECT 1, 'perf_'||g, 'Perf User '||g, 'perf'||g||'@example.com', '138'||lpad((g%100000000)::text,8,'0'), 0, 0, 'normal',
		       now() - (g%90) * interval '1 day', now() - (g%90) * interval '1 day', now(), now()
		FROM generate_series(1, 100000) g`); err != nil {
		panic(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO "admin_log" ("admin_id","username","url","title","content","ip","useragent","createtime")
		SELECT 1, 'admin', '/admin/api/auth/admin/index', '性能测试', '{"result":"成功"}', '127.0.0.1', 'perf',
		       now() - (g%90) * interval '1 day' FROM generate_series(1, 100000) g`); err != nil {
		panic(err)
	}
	fmt.Printf("性能库已就绪：%s（users=100001，admin_log=100000，耗时 %s，管理员 admin / Admin@123456）\n", dbName, time.Since(start).Round(time.Millisecond))
}

type client struct {
	http *http.Client
	csrf string
	base string
	mu   sync.Mutex
}

func newClient(base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{http: &http.Client{Jar: jar, Timeout: 20 * time.Second}, base: base}
}

func (c *client) init() error {
	resp, err := c.http.Get(c.base + "/admin/api/index/init")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var env struct {
		Code any `json:"code"`
		Data struct {
			CSRF string `json:"csrf"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return err
	}
	c.csrf = env.Data.CSRF
	return nil
}

func (c *client) login(username, plain string) (time.Duration, error) {
	if err := c.init(); err != nil {
		return 0, err
	}
	body, _ := json.Marshal(map[string]string{"username": username, "password": plain})
	req, _ := http.NewRequest(http.MethodPost, c.base+"/admin/api/index/login", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", c.csrf)
	start := time.Now()
	resp, err := c.http.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env struct {
		Code any    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(raw, &env)
	if resp.StatusCode != 200 || fmt.Sprint(env.Code) != "1" {
		return elapsed, fmt.Errorf("login failed: status=%d code=%v msg=%s", resp.StatusCode, env.Code, env.Msg)
	}
	// 重新 init 刷新会话与 CSRF
	if err := c.init(); err != nil {
		return elapsed, err
	}
	return elapsed, nil
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	if idx < 0 {
		idx = 0
	}
	return sorted[idx]
}

func runEndpoint(c *client, path string, concurrency int, duration time.Duration) {
	var mu sync.Mutex
	latencies := make([]float64, 0, 4096)
	errorsCount := 0
	deadline := time.Now().Add(duration)
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				start := time.Now()
				req, _ := http.NewRequest(http.MethodGet, c.base+path, nil)
				req.Header.Set("X-Csrf-Token", c.csrf)
				resp, err := c.http.Do(req)
				elapsed := time.Since(start)
				if err != nil {
					mu.Lock()
					errorsCount++
					mu.Unlock()
					continue
				}
				raw, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				ok := resp.StatusCode == 200
				if ok {
					var m map[string]any
					if json.Unmarshal(raw, &m) == nil {
						if c, exists := m["code"]; exists && fmt.Sprint(c) != "1" {
							ok = false
						}
					}
				}
				mu.Lock()
				if ok {
					latencies = append(latencies, float64(elapsed.Microseconds())/1000.0)
				} else {
					errorsCount++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Float64s(latencies)
	total := len(latencies) + errorsCount
	qps := 0.0
	if duration > 0 {
		qps = float64(total) / duration.Seconds()
	}
	fmt.Printf("endpoint=%s concurrency=%d requests=%d errors=%d qps=%.1f p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms\n",
		path, concurrency, total, errorsCount, qps, percentile(latencies, 0.50), percentile(latencies, 0.95),
		percentile(latencies, 0.99), percentile(latencies, 1.0))
}

func run(base string, concurrency int, duration time.Duration, loginSamples int) {
	c := newClient(base)
	if _, err := c.login("admin", "Admin@123456"); err != nil {
		fmt.Fprintln(os.Stderr, "登录失败:", err)
		os.Exit(1)
	}
	endpoints := []string{
		"/admin/api/auth/adminlog/index?offset=0&limit=10&sort=createtime&order=desc",
		"/admin/api/user/user/index?offset=0&limit=10&sort=id&order=desc",
		"/admin/api/user/user/index?offset=0&limit=10&sort=logintime&order=desc",
	}
	for _, ep := range endpoints {
		runEndpoint(c, ep, concurrency, duration)
	}
	// 登录（Argon2id 默认参数）基线：顺序执行若干次
	loginLat := make([]float64, 0, loginSamples)
	success := 0
	for i := 0; i < loginSamples; i++ {
		lc := newClient(base)
		d, err := lc.login("admin", "Admin@123456")
		if err != nil {
			fmt.Fprintln(os.Stderr, "登录基线失败:", err)
			continue
		}
		success++
		loginLat = append(loginLat, float64(d.Microseconds())/1000.0)
	}
	sort.Float64s(loginLat)
	fmt.Printf("login(Argon2id default) samples=%d success=%d p50=%.2fms p95=%.2fms max=%.2fms\n",
		loginSamples, success, percentile(loginLat, 0.50), percentile(loginLat, 0.95), percentile(loginLat, 1.0))
}

func main() {
	mode := flag.String("mode", "all", "seed | run | all")
	adminDSN := flag.String("admin-dsn", envOr("E2E_ADMIN_DSN", "postgres://root@localhost:5432/postgres?sslmode=disable"), "管理库 DSN（用于重建性能库）")
	targetDSN := flag.String("dsn", envOr("PERF_DSN", "postgres://root@localhost:5432/modra_perf?sslmode=disable"), "性能库 DSN（库名以 _perf 结尾）")
	base := flag.String("base", "http://127.0.0.1:18099", "被测服务地址")
	concurrency := flag.Int("concurrency", 10, "并发数")
	duration := flag.Duration("duration", 5*time.Second, "每个接口压测时长")
	loginSamples := flag.Int("login-samples", 3, "登录基线采样次数")
	flag.Parse()
	if *mode == "seed" || *mode == "all" {
		seed(*adminDSN, *targetDSN)
	}
	if *mode == "run" || *mode == "all" {
		run(*base, *concurrency, *duration, *loginSamples)
	}
}
