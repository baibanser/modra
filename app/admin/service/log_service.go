package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/risego/v2/database"
)

const (
	logQueueSize  = 1024
	logBatchSize  = 50
	logFlushEvery = 200 * time.Millisecond
)

type logItem struct {
	entry   model.AdminLog
	barrier chan struct{}
}

// LogService 异步入队写入管理员操作日志，批量落库，停机时排空。
type LogService struct {
	db     *database.DB
	logger *slog.Logger

	ch        chan logItem
	done      chan struct{}
	mu        sync.RWMutex
	closed    bool
	closeOnce sync.Once
}

// NewLogService 构造日志服务并启动后台批量写入 worker。
func NewLogService(db *database.DB, logger *slog.Logger) *LogService {
	if logger == nil {
		logger = slog.Default()
	}
	s := &LogService{
		db:     db,
		logger: logger,
		ch:     make(chan logItem, logQueueSize),
		done:   make(chan struct{}),
	}
	go s.run()
	return s
}

// Write 非阻塞写入一条 admin_log；队列满时丢弃并告警，不影响业务响应。
func (s *LogService) Write(_ context.Context, e model.AdminLog) {
	if e.CreateTime.IsZero() {
		e.CreateTime = time.Now().UTC()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		s.logger.Warn("日志服务已关闭，丢弃操作日志", "url", e.URL)
		return
	}
	select {
	case s.ch <- logItem{entry: e}:
	default:
		s.logger.Warn("操作日志队列已满，丢弃日志", "url", e.URL, "admin_id", e.AdminID)
	}
}

// Flush 等待当前已入队日志全部落库（测试与停机前使用）。
func (s *LogService) Flush(ctx context.Context) error {
	ack := make(chan struct{})
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return nil
	}
	select {
	case s.ch <- logItem{barrier: ack}:
		s.mu.RUnlock()
	case <-ctx.Done():
		s.mu.RUnlock()
		return ctx.Err()
	}
	select {
	case <-ack:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close 停止接收新日志并排空队列后退出 worker。
func (s *LogService) Close(ctx context.Context) error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		close(s.ch)
		s.mu.Unlock()
	})
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *LogService) run() {
	defer close(s.done)
	ticker := time.NewTicker(logFlushEvery)
	defer ticker.Stop()
	pending := make([]logItem, 0, logBatchSize)
	flush := func() {
		if len(pending) == 0 {
			return
		}
		s.writeBatch(pending)
		pending = pending[:0]
	}
	for {
		select {
		case item, ok := <-s.ch:
			if !ok {
				flush()
				return
			}
			if item.barrier != nil {
				flush()
				close(item.barrier)
				continue
			}
			pending = append(pending, item)
			if len(pending) >= logBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *LogService) writeBatch(batch []logItem) {
	if len(batch) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args := make([]any, 0, len(batch)*8)
	var b strings.Builder
	b.WriteString(`INSERT INTO "admin_log" ("admin_id","username","url","title","content","ip","useragent","createtime") VALUES `)
	for i, item := range batch {
		if i > 0 {
			b.WriteByte(',')
		}
		base := i * 8
		fmt.Fprintf(&b, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)", base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8)
		e := item.entry
		args = append(args, e.AdminID, truncate(e.Username, 30), truncate(e.URL, 1500), truncate(e.Title, 100),
			e.Content, truncate(e.IP, 50), truncate(e.UserAgent, 255), e.CreateTime)
	}
	if _, err := s.db.Exec(ctx, b.String(), args...); err != nil {
		s.logger.Warn("批量写入操作日志失败", "count", len(batch), "err", err)
	}
}

var sensitiveKeys = map[string]bool{
	"password": true, "passwd": true, "oldpassword": true, "newpassword": true, "passwordconfirm": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "idtoken": true, "authtoken": true,
	"safecode": true, "captcha": true, "csrf": true, "secret": true, "clientsecret": true,
	"apikey": true, "apisecret": true,
}

const (
	// logFieldMaxRunes 是单个日志参数值的最大字符数；logContentMaxBytes 是整条日志正文上限。
	logFieldMaxRunes   = 500
	logContentMaxBytes = 8 * 1024
)

// normalizeKey 归一化参数键（小写并去除下划线/连字符/空白），
// 使 old_password、new-password、access_token 等命名变体都能稳定命中脱敏规则。
func normalizeKey(k string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', ' ', '\t', '\n', '\r':
			return -1
		}
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, k)
}

func isSensitiveKey(k string) bool {
	n := normalizeKey(k)
	if sensitiveKeys[n] {
		return true
	}
	return strings.HasSuffix(n, "password") || strings.HasSuffix(n, "token") || strings.HasSuffix(n, "secret")
}

// MaskParams 对写请求参数脱敏（password/token/safecode/captcha/_csrf 等替换为 ***），递归处理嵌套结构。
func MaskParams(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if isSensitiveKey(k) {
				out[k] = "***"
				continue
			}
			out[k] = MaskParams(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = MaskParams(val)
		}
		return out
	default:
		return v
	}
}

// sanitizeLogValue 截断过长的日志参数值，避免富文本正文等大字段撑大 admin_log 表。
func sanitizeLogValue(v any) any {
	switch x := v.(type) {
	case string:
		return truncate(x, logFieldMaxRunes)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = sanitizeLogValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = sanitizeLogValue(val)
		}
		return out
	default:
		return v
	}
}

// BuildLogContent 生成 admin_log.content JSON（脱敏 + 单值/整体截断，保证为合法 JSON）。
func BuildLogContent(params map[string]any, result, msg string) string {
	raw, err := json.Marshal(map[string]any{
		"params": sanitizeLogValue(MaskParams(params)),
		"result": truncate(result, 100),
		"msg":    truncate(msg, logFieldMaxRunes),
	})
	if err != nil {
		return `{"params":{},"result":"未知","msg":""}`
	}
	if len(raw) > logContentMaxBytes {
		raw, _ = json.Marshal(map[string]any{
			"params":    map[string]any{"_truncated": true},
			"result":    truncate(result, 100),
			"msg":       truncate(msg, logFieldMaxRunes),
			"truncated": true,
		})
	}
	return string(raw)
}
