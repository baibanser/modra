// Package service 提供跨模块共享的会员 Token 签发、校验与吊销。
// 使用 RiseGo auth.TokenIssuer（HS256）；safecode 绑定会员用户名与密码哈希，
// 改密或改用户名后旧 Token 自动失效；退出/刷新通过缓存吊销 jti。
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/risego/v2/auth"
	"github.com/baibanser/risego/v2/cache"
	cachememory "github.com/baibanser/risego/v2/cache/memory"
	"github.com/baibanser/risego/v2/errs"
)

// UserTokenAudience 会员 Token 的固定 audience。
const UserTokenAudience = "modra-api-user"

const userTokenRevokedKeyPrefix = "user:token:revoked:"

// UserTokenClaims 是校验通过的会员 Token 声明（不含原始 Token 文本）。
type UserTokenClaims struct {
	UserID    int64
	JTI       string
	Username  string
	Safecode  string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// UserToken 是签发给客户端的 Token 信息。
type UserToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	ExpiresAt   int64  `json:"expires_at"`
}

// UserTokenService 会员 Token 签发/校验/吊销服务。
type UserTokenService struct {
	issuer *auth.TokenIssuer
	cache  cache.Store
	pw     *password.Manager
	ttl    time.Duration
}

// NewUserTokenService 构造会员 Token 服务；secret 为空时派生密钥不可预测性由调用方保证
// （bootstrap 始终注入 ADMIN_KEEP_LOGIN_SECRET/RISEGO_AUTH_SECRET 或进程内随机密钥）。
func NewUserTokenService(pw *password.Manager, store cache.Store, secret []byte, ttl time.Duration) *UserTokenService {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if store == nil {
		store = cachememory.New()
	}
	sum := sha256.Sum256(append([]byte("modra-api-user-token|"), secret...))
	issuer, err := auth.NewHS256(sum[:], UserTokenAudience)
	if err != nil {
		panic("service: 初始化会员 Token 签名器失败: " + err.Error())
	}
	return &UserTokenService{issuer: issuer, cache: store, pw: pw, ttl: ttl}
}

func userTokenUnauthorized() error {
	return errs.NewError("unauthorized", "登录已失效，请重新登录", errs.WithStatus(401))
}

func userTokenRevokedKey(jti string) string {
	return userTokenRevokedKeyPrefix + jti
}

// Issue 为会员签发 Token：claims 包含 sub=会员ID、jti、un=用户名、sc=safecode。
func (s *UserTokenService) Issue(userID int64, username, passwordHash string) (*UserToken, error) {
	if userID <= 0 {
		return nil, errs.NewError("invalid_argument", "无效的会员 ID", errs.WithStatus(422))
	}
	jti, err := randomTokenHex(16)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "生成登录令牌失败")
	}
	now := time.Now().UTC()
	claims := auth.Claims{
		Subject:  strconv.FormatInt(userID, 10),
		ID:       jti,
		IssuedAt: now,
		Extra: map[string]any{
			"un": username,
			"sc": s.pw.Safecode(userID, username, passwordHash),
		},
	}
	token, err := s.issuer.IssueWithClaims(claims, s.ttl)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "生成登录令牌失败")
	}
	return &UserToken{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.ttl.Seconds()),
		ExpiresAt:   now.Add(s.ttl).Unix(),
	}, nil
}

// Parse 校验 Token 签名/有效期/audience 与吊销状态，并解析会员声明。
func (s *UserTokenService) Parse(ctx context.Context, token string) (*UserTokenClaims, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, userTokenUnauthorized()
	}
	claims, err := s.issuer.Parse(token)
	if err != nil {
		return nil, userTokenUnauthorized()
	}
	uid, perr := strconv.ParseInt(claims.Subject, 10, 64)
	if perr != nil || uid <= 0 {
		return nil, userTokenUnauthorized()
	}
	if claims.ID != "" {
		exists, cerr := s.cache.Exists(ctx, userTokenRevokedKey(claims.ID))
		if cerr != nil {
			return nil, errs.Wrap(cerr, "internal_error", "校验登录令牌失败")
		}
		if exists {
			return nil, userTokenUnauthorized()
		}
	}
	sc, _ := claims.Extra["sc"].(string)
	un, _ := claims.Extra["un"].(string)
	if sc == "" {
		return nil, userTokenUnauthorized()
	}
	return &UserTokenClaims{
		UserID:    uid,
		JTI:       claims.ID,
		Username:  un,
		Safecode:  sc,
		IssuedAt:  claims.IssuedAt,
		ExpiresAt: claims.ExpiresAt,
	}, nil
}

// Revoke 将 Token 加入吊销缓存直到过期（退出登录、刷新令牌时调用）。
func (s *UserTokenService) Revoke(ctx context.Context, jti string, expiresAt time.Time) error {
	if jti == "" {
		return nil
	}
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return nil
	}
	if err := s.cache.Set(ctx, userTokenRevokedKey(jti), []byte("1"), ttl); err != nil {
		return errs.Wrap(err, "internal_error", "注销登录令牌失败")
	}
	return nil
}

// TTL 返回令牌默认有效期。
func (s *UserTokenService) TTL() time.Duration { return s.ttl }

func randomTokenHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
