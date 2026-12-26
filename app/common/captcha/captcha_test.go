package captcha

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/risego/v2/session"
	"github.com/baibanser/risego/v2/session/memory"
)

func TestGenerate(t *testing.T) {
	code, img, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(code) != Length {
		t.Fatalf("验证码长度 = %d，期望 %d", len(code), Length)
	}
	for _, ch := range code {
		if strings.ContainsRune("0O1lI", ch) {
			t.Fatalf("验证码包含易混淆字符 %q", ch)
		}
		if !strings.ContainsRune(charset, ch) {
			t.Fatalf("验证码包含字符集外字符 %q", ch)
		}
	}
	if !strings.HasPrefix(img, "data:image/png;base64,") || len(img) < 100 {
		t.Fatalf("图片 data URL 异常: %q", img[:min(len(img), 40)])
	}
	// 连续两次应生成不同字符（概率性但极低冲突；仅做冒烟）
	code2, _, err := Generate()
	if err != nil {
		t.Fatalf("Generate second: %v", err)
	}
	if code == code2 {
		t.Log("两次验证码相同（低概率事件，不判失败）")
	}
}

func TestVerifyAndConsume(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0)
	s, err := session.Load(ctx, memory.New(), session.Config{}, "", now)
	if err != nil {
		t.Fatalf("session.Load: %v", err)
	}
	Store(s, "Ab3d", now.Add(TTL))
	if !VerifyAndConsume(s, "ab3D", now.Add(time.Minute)) {
		t.Fatal("正确验证码（忽略大小写）校验失败")
	}
	if s.GetString(codeKey) != "" {
		t.Fatal("验证码使用后未删除")
	}
	if VerifyAndConsume(s, "Ab3d", now.Add(time.Minute)) {
		t.Fatal("验证码应一次性，重放不应通过")
	}

	Store(s, "Xy7z", now.Add(TTL))
	if VerifyAndConsume(s, "Xy7z", now.Add(TTL+time.Second)) {
		t.Fatal("过期验证码不应通过")
	}
	if VerifyAndConsume(s, "anything", now) {
		t.Fatal("无验证码时不应通过")
	}
}
