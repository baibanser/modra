package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/captcha"
	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/session"
)

// AuthService 负责登录、会话校验、keeplogin 自动登录与退出。
type AuthService struct {
	db     *database.DB
	cfg    settings.Config
	pw     *password.Manager
	logger *slog.Logger
	now    func() time.Time
}

// NewAuthService 构造认证服务。
func NewAuthService(db *database.DB, cfg settings.Config, pw *password.Manager, logger *slog.Logger) *AuthService {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthService{db: db, cfg: cfg, pw: pw, logger: logger, now: time.Now}
}

// WithClock 注入时间源（测试用）。
func (s *AuthService) WithClock(now func() time.Time) *AuthService {
	if now != nil {
		s.now = now
	}
	return s
}

// PasswordManager 返回底层密码管理器（供种子/测试使用）。
func (s *AuthService) PasswordManager() *password.Manager { return s.pw }

func authFail(msg string) error { return errs.NewError("admin.invalid", msg) }

// LoginInput 登录入参。
type LoginInput struct {
	Username  string
	Password  string
	Captcha   string
	KeepLogin bool
	IP        string
	UserAgent string
	Session   *session.Session
}

// LoginOutput 登录结果。
type LoginOutput struct {
	Admin          *model.Admin
	KeepLoginValue string
	KeepLoginTTL   time.Duration
}

// Login 执行验证码校验、失败锁定、密码校验、失败计数与登录态建立。
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	if s.db == nil {
		return nil, authFail("数据库未配置，请设置 RISEGO_DATABASE_DSN 后重启服务")
	}
	now := s.now().UTC()
	username := strings.TrimSpace(in.Username)
	if n := len([]rune(username)); n < 3 || n > 20 {
		return nil, authFail("用户名长度必须在3-20位")
	}
	if n := len(in.Password); n < 3 || n > 30 {
		return nil, authFail("密码长度必须在3-30位")
	}
	if s.cfg.Login.Captcha && !captcha.VerifyAndConsume(in.Session, in.Captcha, now) {
		return nil, authFail("验证码错误")
	}

	admin, err := s.findAdmin(ctx, `lower("username")=lower($1)`, username)
	if err != nil {
		return nil, err
	}
	if admin == nil {
		// 账号不存在时也执行一次假校验，保持恒时并避免账号枚举。
		_ = s.pw.Verify("", in.Password)
		return nil, authFail("用户名或密码错误")
	}
	if admin.Status != "normal" {
		_ = s.pw.Verify("", in.Password)
		return nil, authFail("用户名或密码错误")
	}
	if s.cfg.Login.FailureRetry && admin.LoginFailure >= s.cfg.Login.MaxFailure &&
		admin.UpdateTime != nil && now.Sub(*admin.UpdateTime) < 24*time.Hour {
		// 统一失败文案，避免暴露账号是否存在/是否被锁定。
		_ = s.pw.Verify("", in.Password)
		return nil, authFail("用户名或密码错误")
	}
	if !s.pw.Verify(admin.Password, in.Password) {
		if _, uerr := s.db.Exec(ctx,
			`UPDATE "admin" SET "loginfailure"="loginfailure"+1, "updatetime"=$1 WHERE "id"=$2`, now, admin.ID); uerr != nil {
			s.logger.Warn("记录登录失败次数失败", "admin_id", admin.ID, "err", uerr)
		}
		return nil, authFail("用户名或密码错误")
	}

	token, err := randomToken()
	if err != nil {
		return nil, dberr.Wrap(err, "生成登录令牌失败")
	}
	if _, err := s.db.Exec(ctx, `UPDATE "admin" SET "loginfailure"=0, "logintime"=$1, "loginip"=$2, "token"=$3, "updatetime"=$1 WHERE "id"=$4`,
		now, in.IP, token, admin.ID); err != nil {
		return nil, dberr.Wrap(err, "更新登录状态失败")
	}
	admin.LoginFailure = 0
	admin.LoginTime = &now
	admin.LoginIP = in.IP
	admin.Token = token
	admin.UpdateTime = &now

	if err := s.writeLog(ctx, admin.ID, admin.Username, "/admin/api/index/login", "登录",
		map[string]any{"params": map[string]any{"username": username}, "result": "成功", "msg": "登录成功"},
		in.IP, in.UserAgent, now); err != nil {
		s.logger.Warn("写入登录日志失败", "admin_id", admin.ID, "err", err)
	}

	if err := s.EstablishSession(in.Session, admin); err != nil {
		return nil, err
	}

	out := &LoginOutput{Admin: admin}
	if in.KeepLogin {
		ttl := time.Duration(s.cfg.Login.KeepHours) * time.Hour
		expire := now.Add(ttl).Unix()
		out.KeepLoginValue = s.pw.SignKeepLogin(admin.ID, true, expire, s.keepLoginCredential(admin), now)
		out.KeepLoginTTL = ttl
	}
	return out, nil
}

// EstablishSession 轮换会话 ID 并写入登录态。
func (s *AuthService) EstablishSession(sess *session.Session, admin *model.Admin) error {
	if sess == nil || admin == nil {
		return errs.NewError("internal_error", "会话不可用")
	}
	sess.Regenerate()
	sess.Set(SessionAdminID, admin.ID)
	sess.Set(SessionToken, admin.Token)
	sess.Set(SessionSafe, s.pw.Safecode(admin.ID, admin.Username, admin.Password))
	return nil
}

// ClearSession 清理会话中的管理员登录态（保留 CSRF 等匿名数据）。
func (s *AuthService) ClearSession(sess *session.Session) {
	if sess == nil {
		return
	}
	sess.Delete(SessionAdminID)
	sess.Delete(SessionToken)
	sess.Delete(SessionSafe)
}

// VerifySession 校验当前会话是否仍有效（用户存在、normal、safecode、可选单点/登录 IP）。
func (s *AuthService) VerifySession(ctx context.Context, adminID int64, token, safecode, ip string) (*model.Admin, bool) {
	if adminID <= 0 {
		return nil, false
	}
	admin, err := s.findAdmin(ctx, `"id"=$1`, adminID)
	if err != nil || admin == nil {
		return nil, false
	}
	if admin.Status != "normal" {
		return nil, false
	}
	expected := s.pw.Safecode(admin.ID, admin.Username, admin.Password)
	if subtle.ConstantTimeCompare([]byte(safecode), []byte(expected)) != 1 {
		return nil, false
	}
	if s.cfg.Login.Unique && admin.Token != token {
		return nil, false
	}
	if s.cfg.Login.IPCheck && admin.LoginIP != ip {
		return nil, false
	}
	return admin, true
}

// TryKeepLogin 用 fastadmin_keeplogin Cookie 尝试自动登录；有效时重建登录态并返回管理员。
func (s *AuthService) TryKeepLogin(ctx context.Context, sess *session.Session, cookieValue, ip string) (*model.Admin, error) {
	if cookieValue == "" || sess == nil {
		return nil, nil
	}
	parts := strings.Split(cookieValue, "|")
	if len(parts) != 4 {
		return nil, nil
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		return nil, nil
	}
	admin, err := s.findAdmin(ctx, `"id"=$1`, id)
	if err != nil || admin == nil || admin.Status != "normal" {
		return nil, err
	}
	kl, ok := s.pw.VerifyKeepLogin(cookieValue, s.keepLoginCredential(admin), s.now().UTC())
	if !ok || kl.AdminID != admin.ID {
		return nil, nil
	}
	if s.cfg.Login.IPCheck && admin.LoginIP != ip {
		return nil, nil
	}
	if err := s.EstablishSession(sess, admin); err != nil {
		return nil, err
	}
	return admin, nil
}

// Logout 清理管理员 token、销毁会话并记录退出日志。
func (s *AuthService) Logout(ctx context.Context, admin *model.Admin, sess *session.Session, ip, ua string) {
	now := s.now().UTC()
	if admin != nil {
		if _, err := s.db.Exec(ctx, `UPDATE "admin" SET "token"='' WHERE "id"=$1`, admin.ID); err != nil {
			s.logger.Warn("清理登录令牌失败", "admin_id", admin.ID, "err", err)
		}
		if err := s.writeLog(ctx, admin.ID, admin.Username, "/admin/api/index/logout", "退出",
			map[string]any{"result": "成功", "msg": "退出成功"}, ip, ua, now); err != nil {
			s.logger.Warn("写入退出日志失败", "admin_id", admin.ID, "err", err)
		}
	}
	if sess != nil {
		sess.Destroy()
	}
}

func (s *AuthService) findAdmin(ctx context.Context, where string, arg any) (*model.Admin, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","username",COALESCE("nickname",''),COALESCE("password",''),
		COALESCE("avatar",''),COALESCE("email",''),COALESCE("mobile",''),"loginfailure","logintime",
		COALESCE("loginip",''),"createtime","updatetime",COALESCE("token",''),"status"
		FROM "admin" WHERE `+where+` LIMIT 1`, arg)
	if err != nil {
		return nil, dberr.Wrap(err, "查询管理员失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var a model.Admin
	if err := rows.Scan(&a.ID, &a.Username, &a.Nickname, &a.Password, &a.Avatar, &a.Email, &a.Mobile,
		&a.LoginFailure, &a.LoginTime, &a.LoginIP, &a.CreateTime, &a.UpdateTime, &a.Token, &a.Status); err != nil {
		return nil, dberr.Wrap(err, "读取管理员失败")
	}
	return &a, rows.Err()
}

func (s *AuthService) writeLog(ctx context.Context, adminID int64, username, url, title string, content map[string]any,
	ip, ua string, now time.Time) error {
	raw, err := json.Marshal(content)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO "admin_log" ("admin_id","username","url","title","content","ip","useragent","createtime")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, adminID, username, truncate(url, 1500), title, string(raw), ip, truncate(ua, 255), now)
	return err
}

// keepLoginCredential 组合 token 与 safecode 作为 keeplogin HMAC 的凭据部分。
func (s *AuthService) keepLoginCredential(admin *model.Admin) string {
	return admin.Token + ":" + s.pw.Safecode(admin.ID, admin.Username, admin.Password)
}

func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// GroupIDs 返回管理员所属角色组 ID 列表（供 init 下发，前端用于禁用自己所属组的操作）。
func (s *AuthService) GroupIDs(ctx context.Context, adminID int64) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT "group_id" FROM "auth_group_access" WHERE "admin_id"=$1 ORDER BY "group_id"`, adminID)
	if err != nil {
		return nil, dberr.Wrap(err, "查询管理员角色组失败")
	}
	defer rows.Close()
	out := make([]int64, 0, 4)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, dberr.Wrap(err, "读取管理员角色组失败")
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// RefreshSession 依据数据库最新管理员记录刷新当前会话的 safecode/token（改密后保持当前会话有效）。
func (s *AuthService) RefreshSession(ctx context.Context, sess *session.Session, adminID int64) error {
	admin, err := s.findAdmin(ctx, `"id"=$1`, adminID)
	if err != nil {
		return err
	}
	if admin == nil {
		return errs.NewError("not_found", "未找到管理员")
	}
	return s.EstablishSession(sess, admin)
}
