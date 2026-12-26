// Package password 统一后台密码哈希（Argon2id PHC 串）与基于服务端密钥的签名：
// safecode（会话防改密/改名）与 keeplogin Cookie（HMAC-SHA256）。
package password

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/risego/v2/crypt"
)

const keepLoginPurpose = "keeplogin"

// Manager 绑定哈希参数与签名密钥。
type Manager struct {
	hasher *crypt.Hasher
	secret []byte
}

// New 使用给定 Argon2id 参数构造（生产用 crypt.DefaultParams，测试可用 crypt.TestParams）。
func New(secret []byte, params crypt.Params) *Manager {
	return &Manager{hasher: crypt.NewHasher(params), secret: append([]byte(nil), secret...)}
}

// Default 生产参数（m=64MiB, t=3, p=4）。
func Default(secret []byte) *Manager {
	return New(secret, crypt.DefaultParams())
}

// Test 低成本参数，仅用于测试。
func Test(secret []byte) *Manager {
	return New(secret, crypt.TestParams())
}

// Hash 生成 Argon2id PHC 串。
func (m *Manager) Hash(plain string) (string, error) {
	return m.hasher.Hash(plain)
}

// Verify 校验密码；哈希非法或账号不存在时由 VerifyOrDummy 执行等时假校验并返回 false。
func (m *Manager) Verify(hash, plain string) bool {
	return m.hasher.VerifyOrDummy(hash, plain)
}

func (m *Manager) mac(parts ...string) string {
	h := hmac.New(sha256.New, m.secret)
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte("|"))
		}
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Safecode 生成会话安全码：HMAC-SHA256(secret, "safecode|id|username|passwordHash")。
// 改密或改用户名后密码哈希/用户名变化，旧会话自动失效。
func (m *Manager) Safecode(id int64, username, passwordHash string) string {
	return m.mac("safecode", strconv.FormatInt(id, 10), username, passwordHash)
}

// KeepLogin 是解析后的 keeplogin Cookie。
type KeepLogin struct {
	AdminID int64
	Keep    bool
	Expire  int64
}

// SignKeepLogin 生成 Cookie 值：id|keeptime|expiretime|HMAC(secret, "keeplogin|id|keeptime|expiretime|credential")。
// credential 由调用方组合 admin.token 与 safecode 派生，不出现在 Cookie 中；
// 改密/改用户名/重新登录后旧 Cookie 自动失效。
func (m *Manager) SignKeepLogin(id int64, keep bool, expire int64, credential string, now time.Time) string {
	keepInt := "0"
	if keep {
		keepInt = "1"
	}
	_ = now
	sig := m.mac(keepLoginPurpose, strconv.FormatInt(id, 10), keepInt, strconv.FormatInt(expire, 10), credential)
	return strings.Join([]string{strconv.FormatInt(id, 10), keepInt, strconv.FormatInt(expire, 10), sig}, "|")
}

// VerifyKeepLogin 校验 Cookie 格式、HMAC 与过期时间；credential 必须与签发时一致。
func (m *Manager) VerifyKeepLogin(value string, credential string, now time.Time) (KeepLogin, bool) {
	var out KeepLogin
	parts := strings.Split(strings.TrimSpace(value), "|")
	if len(parts) != 4 {
		return out, false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		return out, false
	}
	if parts[1] != "1" && parts[1] != "0" {
		return out, false
	}
	expire, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || expire <= 0 {
		return out, false
	}
	if now.Unix() >= expire {
		return out, false
	}
	expected := m.mac(keepLoginPurpose, parts[0], parts[1], parts[2], credential)
	if !hmac.Equal([]byte(strings.ToLower(parts[3])), []byte(expected)) {
		return out, false
	}
	out = KeepLogin{AdminID: id, Keep: parts[1] == "1", Expire: expire}
	return out, true
}

// ErrKeepLoginInvalid 用于调用方统一错误语义。
var ErrKeepLoginInvalid = errors.New("keeplogin 无效")
