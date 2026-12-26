package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/app/common/password"
	cservice "github.com/baibanser/modra/app/common/service"
	cachememory "github.com/baibanser/risego/v2/cache/memory"
)

func TestUserTokenServiceIssueParseRevoke(t *testing.T) {
	ctx := context.Background()
	secret := []byte("user-token-test-secret-0123456789")
	pw := password.Test(secret)
	store := cachememory.New()
	svc := cservice.NewUserTokenService(pw, store, secret, time.Hour)

	tok, err := svc.Issue(42, "alice", "hash-value")
	if err != nil {
		t.Fatalf("签发 Token 失败: %v", err)
	}
	if tok.AccessToken == "" || tok.TokenType != "Bearer" || tok.ExpiresIn != 3600 || tok.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("Token 信息异常: %+v", tok)
	}
	claims, err := svc.Parse(ctx, tok.AccessToken)
	if err != nil {
		t.Fatalf("校验 Token 失败: %v", err)
	}
	if claims.UserID != 42 || claims.Username != "alice" || claims.JTI == "" {
		t.Fatalf("Token 声明异常: %+v", claims)
	}
	if claims.Safecode != pw.Safecode(42, "alice", "hash-value") {
		t.Fatalf("safecode 不一致: %q", claims.Safecode)
	}

	// 其他密钥签发的 Token 验签失败
	other := cservice.NewUserTokenService(pw, store, []byte("another-secret-0123456789abcdef"), time.Hour)
	if _, err := other.Parse(ctx, tok.AccessToken); err == nil || !strings.Contains(err.Error(), "登录已失效") {
		t.Fatalf("不同密钥 Token 应校验失败: %v", err)
	}
	// 篡改/空 Token
	if _, err := svc.Parse(ctx, tok.AccessToken+"x"); err == nil {
		t.Fatal("篡改 Token 应校验失败")
	}
	if _, err := svc.Parse(ctx, ""); err == nil {
		t.Fatal("空 Token 应校验失败")
	}

	// 吊销后失效
	if err := svc.Revoke(ctx, claims.JTI, claims.ExpiresAt); err != nil {
		t.Fatalf("吊销 Token 失败: %v", err)
	}
	if _, err := svc.Parse(ctx, tok.AccessToken); err == nil || !strings.Contains(err.Error(), "登录已失效") {
		t.Fatalf("吊销后 Token 应失效: %v", err)
	}
	// 已过期 Token 吊销为无操作
	if err := svc.Revoke(ctx, "expired-jti", time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("过期 Token 吊销不应报错: %v", err)
	}
}
