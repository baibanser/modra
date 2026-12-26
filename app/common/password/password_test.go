package password

import (
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	m := Test([]byte("01234567890123456789012345678901"))
	hash, err := m.Hash("Admin@123456")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if hash == "Admin@123456" || len(hash) < 40 {
		t.Fatalf("哈希异常: %q", hash)
	}
	if !m.Verify(hash, "Admin@123456") {
		t.Fatal("正确密码校验失败")
	}
	if m.Verify(hash, "wrong-password") {
		t.Fatal("错误密码校验通过")
	}
	// 账号不存在/哈希为空时也必须返回 false，不 panic
	if m.Verify("", "Admin@123456") {
		t.Fatal("空哈希不应校验通过")
	}
}

func TestSafecodeChangesWithCredential(t *testing.T) {
	m := Test([]byte("secret-secret-secret-secret-secret"))
	h1, _ := m.Hash("p1")
	h2, _ := m.Hash("p2")
	a := m.Safecode(1, "admin", h1)
	b := m.Safecode(1, "admin", h2)
	if a == b {
		t.Fatal("改密后 safecode 应变化")
	}
	if a != m.Safecode(1, "admin", h1) {
		t.Fatal("相同输入 safecode 应稳定")
	}
	if a == m.Safecode(1, "admin2", h1) {
		t.Fatal("改名后 safecode 应变化")
	}
}

func TestKeepLoginSignVerify(t *testing.T) {
	m := Test([]byte("secret-secret-secret-secret-secret"))
	now := time.Unix(1_700_000_000, 0)
	cred := "token-abc:safecode-xyz"
	val := m.SignKeepLogin(1, true, now.Add(24*time.Hour).Unix(), cred, now)
	kl, ok := m.VerifyKeepLogin(val, cred, now)
	if !ok || kl.AdminID != 1 || !kl.Keep {
		t.Fatalf("合法 Cookie 校验失败: ok=%v kl=%+v", ok, kl)
	}
	if _, ok := m.VerifyKeepLogin(val, "other-cred", now); ok {
		t.Fatal("凭据变化后 Cookie 仍有效")
	}
	if _, ok := m.VerifyKeepLogin(val, cred, now.Add(25*time.Hour)); ok {
		t.Fatal("过期 Cookie 仍有效")
	}
	if _, ok := m.VerifyKeepLogin(val+"x", cred, now); ok {
		t.Fatal("篡改 Cookie 仍有效")
	}
	if _, ok := m.VerifyKeepLogin("bad", cred, now); ok {
		t.Fatal("畸形 Cookie 不应通过")
	}
}
