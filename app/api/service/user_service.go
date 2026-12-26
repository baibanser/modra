package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/api/settings"
	"github.com/baibanser/modra/app/common/model"
	"github.com/baibanser/modra/app/common/password"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/jackc/pgx/v5/pgconn"
)

// UserService 会员账号业务：注册、登录、退出、资料维护与改密。
type UserService struct {
	db     *database.DB
	pw     *password.Manager
	tokens *cservice.UserTokenService
	cfg    settings.Config
	logger *slog.Logger
	now    func() time.Time
}

// NewUserService 构造 API 会员服务。
func NewUserService(db *database.DB, pw *password.Manager, cfg settings.Config, tokens *cservice.UserTokenService, logger *slog.Logger) *UserService {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserService{db: db, pw: pw, tokens: tokens, cfg: cfg.WithDefaults(), logger: logger, now: time.Now}
}

// WithClock 注入时间源（测试用）。
func (s *UserService) WithClock(now func() time.Time) *UserService {
	if now != nil {
		s.now = now
	}
	return s
}

var (
	apiUsernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,30}$`)
	apiEmailRe    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	apiMobileRe   = regexp.MustCompile(`^1[3-9]\d{9}$`)
	apiDateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func apiLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

func invalidArg(msg string) error {
	return errs.NewError("invalid_argument", msg, errs.WithStatus(422))
}

func loginFail(msg string) error {
	return errs.NewError("unauthorized", msg, errs.WithStatus(401))
}

func forbiddenErr(msg string) error {
	return errs.NewError("forbidden", msg, errs.WithStatus(403))
}

const userSelectColumns = `"id","group_id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("password",''),
	COALESCE("email",''),COALESCE("mobile",''),COALESCE("avatar",''),"level","gender","birthday",COALESCE("bio",''),
	COALESCE("money",0)::text,"score","successions","maxsuccessions","prevtime","logintime",COALESCE("loginip",''),
	"loginfailure","loginfailuretime",COALESCE("joinip",''),"jointime","createtime","updatetime",
	COALESCE("status",'normal'),COALESCE("verification",'')`

func scanUserRow(rows database.Rows) (*model.User, error) {
	var u model.User
	if err := rows.Scan(&u.ID, &u.GroupID, &u.Username, &u.Nickname, &u.Password, &u.Email, &u.Mobile, &u.Avatar,
		&u.Level, &u.Gender, &u.Birthday, &u.Bio, &u.Money, &u.Score, &u.Successions, &u.MaxSuccessions,
		&u.PrevTime, &u.LoginTime, &u.LoginIP, &u.LoginFailure, &u.LoginFailTime, &u.JoinIP, &u.JoinTime,
		&u.CreateTime, &u.UpdateTime, &u.Status, &u.Verification); err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *UserService) findUser(ctx context.Context, where string, args ...any) (*model.User, error) {
	if s.db == nil {
		return nil, errs.NewError("internal_error", "数据库未配置")
	}
	rows, err := s.db.Query(ctx, `SELECT `+userSelectColumns+` FROM "users" WHERE `+where+` LIMIT 1`, args...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询会员失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	u, err := scanUserRow(rows)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取会员失败")
	}
	return u, rows.Err()
}

func (s *UserService) findUserByID(ctx context.Context, id int64) (*model.User, error) {
	return s.findUser(ctx, `"id"=$1`, id)
}

// findUserByAccount 按用户名/邮箱（大小写不敏感）或手机号查找会员，用户名优先。
func (s *UserService) findUserByAccount(ctx context.Context, account string) (*model.User, error) {
	return s.findUser(ctx,
		`lower("username")=lower($1) OR lower("email")=lower($1) OR ("mobile"<>'' AND "mobile"=$1) ORDER BY CASE WHEN lower("username")=lower($1) THEN 0 ELSE 1 END`,
		account)
}

func (s *UserService) countUsers(ctx context.Context, sql string, args ...any) (int64, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "校验会员信息失败")
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, errs.Wrap(err, "internal_error", "读取校验结果失败")
		}
	}
	return n, rows.Err()
}

func uniqueConflict(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "users_username_lower_key":
		return invalidArg("用户名已存在")
	case "users_email_lower_key":
		return invalidArg("邮箱已存在")
	case "users_mobile_unique_key":
		return invalidArg("手机号已存在")
	default:
		return invalidArg("用户名、邮箱或手机号已存在")
	}
}

// UserProfile 是对外输出的会员资料（不含密码、登录失败等技术字段）。
type UserProfile struct {
	ID             int64  `json:"id"`
	GroupID        int64  `json:"group_id"`
	GroupName      string `json:"group_name"`
	Username       string `json:"username"`
	Nickname       string `json:"nickname"`
	Email          string `json:"email"`
	Mobile         string `json:"mobile"`
	Avatar         string `json:"avatar"`
	Level          int16  `json:"level"`
	Gender         int16  `json:"gender"`
	Birthday       string `json:"birthday"`
	Bio            string `json:"bio"`
	Money          string `json:"money"`
	Score          int    `json:"score"`
	Successions    int    `json:"successions"`
	MaxSuccessions int    `json:"maxsuccessions"`
	PrevTime       *int64 `json:"prevtime"`
	LoginTime      *int64 `json:"logintime"`
	LoginIP        string `json:"loginip"`
	JoinIP         string `json:"joinip"`
	JoinTime       *int64 `json:"jointime"`
	CreateTime     *int64 `json:"createtime"`
}

func unixPtr(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	v := t.Unix()
	return &v
}

func (s *UserService) groupName(ctx context.Context, id int64) (string, error) {
	if id <= 0 {
		return "", nil
	}
	rows, err := s.db.Query(ctx, `SELECT COALESCE("name",'') FROM "user_group" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return "", errs.Wrap(err, "internal_error", "查询会员组失败")
	}
	defer rows.Close()
	var name string
	if rows.Next() {
		if err := rows.Scan(&name); err != nil {
			return "", errs.Wrap(err, "internal_error", "读取会员组失败")
		}
	}
	return name, rows.Err()
}

func (s *UserService) profileFromUser(ctx context.Context, u *model.User) (*UserProfile, error) {
	groupName, err := s.groupName(ctx, u.GroupID)
	if err != nil {
		return nil, err
	}
	birthday := ""
	if u.Birthday != nil {
		birthday = u.Birthday.In(apiLoc()).Format("2006-01-02")
	}
	return &UserProfile{
		ID:             u.ID,
		GroupID:        u.GroupID,
		GroupName:      groupName,
		Username:       u.Username,
		Nickname:       u.Nickname,
		Email:          u.Email,
		Mobile:         u.Mobile,
		Avatar:         u.Avatar,
		Level:          u.Level,
		Gender:         u.Gender,
		Birthday:       birthday,
		Bio:            u.Bio,
		Money:          cservice.FormatMoney(u.Money),
		Score:          u.Score,
		Successions:    u.Successions,
		MaxSuccessions: u.MaxSuccessions,
		PrevTime:       unixPtr(u.PrevTime),
		LoginTime:      unixPtr(u.LoginTime),
		LoginIP:        u.LoginIP,
		JoinIP:         u.JoinIP,
		JoinTime:       unixPtr(u.JoinTime),
		CreateTime:     unixPtr(u.CreateTime),
	}, nil
}

// RegisterInput 注册入参。
type RegisterInput struct {
	Username        string `json:"username" form:"username"`
	Password        string `json:"password" form:"password"`
	PasswordConfirm string `json:"password_confirm" form:"password_confirm"`
	Email           string `json:"email" form:"email"`
	Mobile          string `json:"mobile" form:"mobile"`
	Nickname        string `json:"nickname" form:"nickname"`
	IP              string `json:"-" form:"-"`
}

func (s *UserService) defaultGroupID(ctx context.Context) (int64, error) {
	id := s.cfg.DefaultGroupID
	rows, err := s.db.Query(ctx, `SELECT "id" FROM "user_group" WHERE "id"=$1 AND "status"='normal' LIMIT 1`, id)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "查询默认会员组失败")
	}
	ok := rows.Next()
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, errs.Wrap(err, "internal_error", "查询默认会员组失败")
	}
	if !ok {
		return 0, errs.NewError("internal_error", "默认会员组不存在或已禁用")
	}
	return id, nil
}

// Register 注册新会员；默认分配配置的会员组，状态为 normal。
func (s *UserService) Register(ctx context.Context, in RegisterInput) (*UserProfile, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.TrimSpace(in.Email)
	in.Mobile = strings.TrimSpace(in.Mobile)
	in.Nickname = strings.TrimSpace(in.Nickname)
	if !apiUsernameRe.MatchString(in.Username) {
		return nil, invalidArg("用户名必须为3-30位字母、数字或下划线")
	}
	if n := len([]rune(in.Password)); n < 6 || n > 30 {
		return nil, invalidArg("密码长度必须在6-30位")
	}
	if in.PasswordConfirm != "" && in.PasswordConfirm != in.Password {
		return nil, invalidArg("两次输入的密码不一致")
	}
	if in.Email == "" || len(in.Email) > 100 || !apiEmailRe.MatchString(in.Email) {
		return nil, invalidArg("邮箱格式不正确")
	}
	if in.Mobile != "" && !apiMobileRe.MatchString(in.Mobile) {
		return nil, invalidArg("手机号格式不正确")
	}
	if in.Nickname == "" {
		in.Nickname = in.Username
	}
	if n := len([]rune(in.Nickname)); n > 50 {
		return nil, invalidArg("昵称不能超过50个字符")
	}
	n, err := s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE lower("username")=lower($1)`, in.Username)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, invalidArg("用户名已存在")
	}
	n, err = s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE lower("email")=lower($1)`, in.Email)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, invalidArg("邮箱已存在")
	}
	if in.Mobile != "" {
		n, err = s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE "mobile"=$1`, in.Mobile)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, invalidArg("手机号已存在")
		}
	}
	groupID, err := s.defaultGroupID(ctx)
	if err != nil {
		return nil, err
	}
	hash, err := s.pw.Hash(in.Password)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "密码加密失败")
	}
	now := s.now().UTC()
	rows, err := s.db.Query(ctx,
		`INSERT INTO "users" ("group_id","username","nickname","password","email","mobile","avatar","level","gender",
			"bio","money","score","successions","maxsuccessions","joinip","jointime","createtime","updatetime",
			"status","verification")
		VALUES ($1,$2,$3,$4,$5,$6,'',0,0,'',0,0,1,1,$7,$8,$8,$8,'normal','')
		RETURNING "id"`,
		groupID, in.Username, in.Nickname, hash, in.Email, in.Mobile, strings.TrimSpace(in.IP), now)
	if err != nil {
		if conflict := uniqueConflict(err); conflict != nil {
			return nil, conflict
		}
		return nil, errs.Wrap(err, "internal_error", "注册会员失败")
	}
	var id int64
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取新会员 ID 失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		if conflict := uniqueConflict(err); conflict != nil {
			return nil, conflict
		}
		return nil, errs.Wrap(err, "internal_error", "注册会员失败")
	}
	u, err := s.findUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errs.NewError("internal_error", "读取新会员失败")
	}
	return s.profileFromUser(ctx, u)
}

// LoginInput 登录入参（account 支持用户名/邮箱/手机号）。
type LoginInput struct {
	Account  string `json:"account"`
	Username string `json:"username"`
	Password string `json:"password"`
	IP       string `json:"-"`
}

// AuthResult 登录/刷新/改密成功后的令牌与会员资料。
type AuthResult struct {
	Token     string       `json:"token"`
	TokenType string       `json:"token_type"`
	ExpiresIn int64        `json:"expires_in"`
	ExpiresAt int64        `json:"expires_at"`
	User      *UserProfile `json:"user"`
}

func (s *UserService) issueAuthResult(ctx context.Context, u *model.User) (*AuthResult, error) {
	tok, err := s.tokens.Issue(u.ID, u.Username, u.Password)
	if err != nil {
		return nil, err
	}
	profile, err := s.profileFromUser(ctx, u)
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		Token:     tok.AccessToken,
		TokenType: tok.TokenType,
		ExpiresIn: tok.ExpiresIn,
		ExpiresAt: tok.ExpiresAt,
		User:      profile,
	}, nil
}

func dayKey(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}

// Login 校验账号密码、失败锁定与状态，更新登录统计并签发 Token。
func (s *UserService) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	account := strings.TrimSpace(in.Account)
	if account == "" {
		account = strings.TrimSpace(in.Username)
	}
	if account == "" {
		return nil, invalidArg("账号不能为空")
	}
	if in.Password == "" {
		return nil, invalidArg("密码不能为空")
	}
	now := s.now().UTC()
	u, err := s.findUserByAccount(ctx, account)
	if err != nil {
		return nil, err
	}
	if u == nil {
		_ = s.pw.Verify("", in.Password)
		return nil, loginFail("用户名或密码错误")
	}
	if s.cfg.Login.FailureRetry && int(u.LoginFailure) >= s.cfg.Login.MaxFailure {
		lockUntil := now.Add(-time.Second)
		if u.LoginFailTime != nil {
			lockUntil = u.LoginFailTime.Add(time.Duration(s.cfg.Login.LockHours) * time.Hour)
		}
		if now.Before(lockUntil) {
			_ = s.pw.Verify("", in.Password)
			return nil, forbiddenErr(fmt.Sprintf("账号已锁定，请 %d 小时后再试", s.cfg.Login.LockHours))
		}
	}
	if !s.pw.Verify(u.Password, in.Password) {
		if _, uerr := s.db.Exec(ctx,
			`UPDATE "users" SET "loginfailure"="loginfailure"+1,"loginfailuretime"=$1,"updatetime"=$1 WHERE "id"=$2`,
			now, u.ID); uerr != nil {
			s.logger.Warn("记录会员登录失败次数失败", "user_id", u.ID, "err", uerr)
		}
		return nil, loginFail("用户名或密码错误")
	}
	if u.Status != "normal" {
		return nil, forbiddenErr("账号已被禁用")
	}

	loc := apiLoc()
	successions := 1
	if u.LoginTime != nil {
		today := dayKey(now, loc)
		yesterday := dayKey(now.AddDate(0, 0, -1), loc)
		oldDay := dayKey(*u.LoginTime, loc)
		switch oldDay {
		case today:
			successions = max(u.Successions, 1)
		case yesterday:
			successions = max(u.Successions, 0) + 1
		default:
			successions = 1
		}
	}
	maxSuccessions := max(u.MaxSuccessions, successions)
	if _, err := s.db.Exec(ctx,
		`UPDATE "users" SET "loginfailure"=0,"loginfailuretime"=NULL,"prevtime"="logintime","logintime"=$1,
			"loginip"=$2,"successions"=$3,"maxsuccessions"=$4,"updatetime"=$1 WHERE "id"=$5`,
		now, strings.TrimSpace(in.IP), successions, maxSuccessions, u.ID); err != nil {
		return nil, errs.Wrap(err, "internal_error", "更新登录状态失败")
	}
	u.LoginFailure = 0
	u.LoginFailTime = nil
	u.PrevTime = u.LoginTime
	u.LoginTime = &now
	u.LoginIP = strings.TrimSpace(in.IP)
	u.Successions = successions
	u.MaxSuccessions = maxSuccessions
	u.UpdateTime = &now
	return s.issueAuthResult(ctx, u)
}

// Authenticate 校验 Bearer Token 与会员当前状态/safecode；改密后旧 Token 自动失效。
func (s *UserService) Authenticate(ctx context.Context, rawToken string) (*Identity, error) {
	claims, err := s.tokens.Parse(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	u, err := s.findUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrNoIdentity
	}
	if u.Status != "normal" {
		return nil, forbiddenErr("账号已被禁用")
	}
	expected := s.pw.Safecode(u.ID, u.Username, u.Password)
	if subtle.ConstantTimeCompare([]byte(claims.Safecode), []byte(expected)) != 1 {
		return nil, ErrNoIdentity
	}
	return &Identity{User: u, Token: claims}, nil
}

// Logout 吊销当前 Token（加入缓存直至过期）。
func (s *UserService) Logout(ctx context.Context, id *Identity) error {
	if id == nil || id.Token == nil {
		return ErrNoIdentity
	}
	return s.tokens.Revoke(ctx, id.Token.JTI, id.Token.ExpiresAt)
}

// Refresh 签发新 Token 并吊销旧 Token。
func (s *UserService) Refresh(ctx context.Context, id *Identity) (*AuthResult, error) {
	if id == nil || id.User == nil {
		return nil, ErrNoIdentity
	}
	res, err := s.issueAuthResult(ctx, id.User)
	if err != nil {
		return nil, err
	}
	if id.Token != nil {
		if rerr := s.tokens.Revoke(ctx, id.Token.JTI, id.Token.ExpiresAt); rerr != nil {
			s.logger.Warn("刷新令牌时吊销旧令牌失败", "user_id", id.User.ID, "err", rerr)
		}
	}
	return res, nil
}

// Center 会员中心：返回当前资料与所属会员组的可用规则节点名。
func (s *UserService) Center(ctx context.Context, id *Identity) (map[string]any, error) {
	if id == nil || id.User == nil {
		return nil, ErrNoIdentity
	}
	profile, err := s.profileFromUser(ctx, id.User)
	if err != nil {
		return nil, err
	}
	rules, err := s.permissions(ctx, id.User.GroupID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"user": profile, "rules": rules}, nil
}

func (s *UserService) permissions(ctx context.Context, groupID int64) ([]string, error) {
	out := make([]string, 0)
	if groupID <= 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `SELECT COALESCE("rules",''),"status" FROM "user_group" WHERE "id"=$1 LIMIT 1`, groupID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询会员权限失败")
	}
	var rulesStr, status string
	found := rows.Next()
	if found {
		if err := rows.Scan(&rulesStr, &status); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取会员权限失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取会员权限失败")
	}
	if !found || status != "normal" {
		return out, nil
	}
	rulesStr = strings.TrimSpace(rulesStr)
	if rulesStr == "" {
		return out, nil
	}
	if rulesStr == "*" {
		qrows, err := s.db.Query(ctx, `SELECT "name" FROM "user_rule" WHERE "status"='normal' ORDER BY "id" ASC`)
		if err != nil {
			return nil, errs.Wrap(err, "internal_error", "查询会员规则失败")
		}
		defer qrows.Close()
		for qrows.Next() {
			var name string
			if err := qrows.Scan(&name); err != nil {
				return nil, errs.Wrap(err, "internal_error", "读取会员规则失败")
			}
			if name != "" {
				out = append(out, name)
			}
		}
		return out, qrows.Err()
	}
	ids := make([]int64, 0, 16)
	for _, tok := range strings.Split(rulesStr, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		n, perr := strconv.ParseInt(tok, 10, 64)
		if perr != nil || n <= 0 {
			continue
		}
		ids = append(ids, n)
	}
	if len(ids) == 0 {
		return out, nil
	}
	qrows, err := s.db.Query(ctx, `SELECT "name" FROM "user_rule" WHERE "id" = ANY($1::bigint[]) AND "status"='normal' ORDER BY "id" ASC`, ids)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询会员规则失败")
	}
	defer qrows.Close()
	for qrows.Next() {
		var name string
		if err := qrows.Scan(&name); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取会员规则失败")
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out, qrows.Err()
}

// Profile 返回当前会员资料。
func (s *UserService) Profile(ctx context.Context, id *Identity) (*UserProfile, error) {
	if id == nil || id.User == nil {
		return nil, ErrNoIdentity
	}
	return s.profileFromUser(ctx, id.User)
}

// ProfileUpdateInput 资料更新入参；字段为 nil 表示保持原值。
type ProfileUpdateInput struct {
	Nickname *string `json:"nickname"`
	Email    *string `json:"email"`
	Mobile   *string `json:"mobile"`
	Avatar   *string `json:"avatar"`
	Gender   *int    `json:"gender"`
	Birthday *string `json:"birthday"`
	Bio      *string `json:"bio"`
}

// UpdateProfile 更新当前会员资料（用户名不可修改）。
func (s *UserService) UpdateProfile(ctx context.Context, id *Identity, in ProfileUpdateInput) (*UserProfile, error) {
	if id == nil || id.User == nil {
		return nil, ErrNoIdentity
	}
	u := id.User
	nickname := u.Nickname
	if in.Nickname != nil {
		nickname = strings.TrimSpace(*in.Nickname)
	}
	email := u.Email
	if in.Email != nil {
		email = strings.TrimSpace(*in.Email)
	}
	mobile := u.Mobile
	if in.Mobile != nil {
		mobile = strings.TrimSpace(*in.Mobile)
	}
	avatar := u.Avatar
	if in.Avatar != nil {
		avatar = strings.TrimSpace(*in.Avatar)
	}
	gender := u.Gender
	if in.Gender != nil {
		gender = int16(*in.Gender)
	}
	bio := u.Bio
	if in.Bio != nil {
		bio = strings.TrimSpace(*in.Bio)
	}
	birthday := u.Birthday
	var birthdayVal *time.Time
	if birthday != nil {
		t := *birthday
		birthdayVal = &t
	}
	if in.Birthday != nil {
		bd := strings.TrimSpace(*in.Birthday)
		if bd == "" {
			birthdayVal = nil
		} else {
			if !apiDateRe.MatchString(bd) {
				return nil, invalidArg("生日格式应为 YYYY-MM-DD")
			}
			loc := apiLoc()
			t, perr := time.ParseInLocation("2006-01-02", bd, loc)
			if perr != nil {
				return nil, invalidArg("生日格式不正确")
			}
			today := s.now().In(loc).Format("2006-01-02")
			if bd > today {
				return nil, invalidArg("生日不能晚于今天")
			}
			birthdayVal = &t
		}
	}
	if n := len([]rune(nickname)); n < 1 || n > 50 {
		return nil, invalidArg("昵称不能为空且不超过50个字符")
	}
	if email == "" || len(email) > 100 || !apiEmailRe.MatchString(email) {
		return nil, invalidArg("邮箱格式不正确")
	}
	if mobile != "" && !apiMobileRe.MatchString(mobile) {
		return nil, invalidArg("手机号格式不正确")
	}
	if len(avatar) > 255 {
		return nil, invalidArg("头像地址不能超过255个字符")
	}
	if gender < 0 || gender > 2 {
		return nil, invalidArg("性别参数非法")
	}
	if n := len([]rune(bio)); n > 100 {
		return nil, invalidArg("签名不能超过100个字符")
	}
	n, err := s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE lower("email")=lower($1) AND "id"<>$2`, email, u.ID)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, invalidArg("邮箱已存在")
	}
	if mobile != "" {
		n, err = s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE "mobile"=$1 AND "id"<>$2`, mobile, u.ID)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, invalidArg("手机号已存在")
		}
	}
	now := s.now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE "users" SET "nickname"=$1,"email"=$2,"mobile"=$3,"avatar"=$4,
		"gender"=$5,"birthday"=$6,"bio"=$7,"updatetime"=$8 WHERE "id"=$9`,
		nickname, email, mobile, avatar, gender, birthdayVal, bio, now, u.ID); err != nil {
		if conflict := uniqueConflict(err); conflict != nil {
			return nil, conflict
		}
		return nil, errs.Wrap(err, "internal_error", "保存会员资料失败")
	}
	u.Nickname, u.Email, u.Mobile, u.Avatar = nickname, email, mobile, avatar
	u.Gender, u.Birthday, u.Bio, u.UpdateTime = gender, birthdayVal, bio, &now
	return s.profileFromUser(ctx, u)
}

// ChangePasswordInput 修改密码入参。
type ChangePasswordInput struct {
	OldPassword     string `json:"old_password" form:"old_password"`
	NewPassword     string `json:"new_password" form:"new_password"`
	ConfirmPassword string `json:"confirm_password" form:"confirm_password"`
}

// ChangePassword 校验原密码并更新密码哈希；旧 Token 因 safecode 变化全部失效，
// 返回使用新哈希签发的 Token（当前会话保持有效）。
func (s *UserService) ChangePassword(ctx context.Context, id *Identity, in ChangePasswordInput) (*AuthResult, error) {
	if id == nil || id.User == nil {
		return nil, ErrNoIdentity
	}
	if in.OldPassword == "" {
		return nil, invalidArg("原密码不能为空")
	}
	if n := len([]rune(in.NewPassword)); n < 6 || n > 30 {
		return nil, invalidArg("新密码长度必须在6-30位")
	}
	if in.ConfirmPassword != "" && in.ConfirmPassword != in.NewPassword {
		return nil, invalidArg("两次输入的新密码不一致")
	}
	if in.NewPassword == in.OldPassword {
		return nil, invalidArg("新密码不能与原密码相同")
	}
	if !s.pw.Verify(id.User.Password, in.OldPassword) {
		return nil, invalidArg("原密码错误")
	}
	hash, err := s.pw.Hash(in.NewPassword)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "密码加密失败")
	}
	now := s.now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE "users" SET "password"=$1,"updatetime"=$2 WHERE "id"=$3`, hash, now, id.User.ID); err != nil {
		return nil, errs.Wrap(err, "internal_error", "修改密码失败")
	}
	id.User.Password = hash
	id.User.UpdateTime = &now
	res, err := s.issueAuthResult(ctx, id.User)
	if err != nil {
		return nil, err
	}
	if id.Token != nil {
		if rerr := s.tokens.Revoke(ctx, id.Token.JTI, id.Token.ExpiresAt); rerr != nil {
			s.logger.Warn("改密后吊销旧令牌失败", "user_id", id.User.ID, "err", rerr)
		}
	}
	return res, nil
}

// CheckAvailable 检查用户名/邮箱/手机号是否可用。
func (s *UserService) CheckAvailable(ctx context.Context, field, value string) (bool, error) {
	field = strings.ToLower(strings.TrimSpace(field))
	value = strings.TrimSpace(value)
	if value == "" {
		return false, invalidArg("校验值不能为空")
	}
	switch field {
	case "username":
		if !apiUsernameRe.MatchString(value) {
			return false, invalidArg("用户名必须为3-30位字母、数字或下划线")
		}
		n, err := s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE lower("username")=lower($1)`, value)
		return n == 0, err
	case "email":
		if len(value) > 100 || !apiEmailRe.MatchString(value) {
			return false, invalidArg("邮箱格式不正确")
		}
		n, err := s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE lower("email")=lower($1)`, value)
		return n == 0, err
	case "mobile":
		if !apiMobileRe.MatchString(value) {
			return false, invalidArg("手机号格式不正确")
		}
		n, err := s.countUsers(ctx, `SELECT count(*)::bigint FROM "users" WHERE "mobile"=$1`, value)
		return n == 0, err
	default:
		return false, invalidArg("不支持的校验字段")
	}
}
