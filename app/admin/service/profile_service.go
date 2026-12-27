package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// ProfileService 当前管理员个人资料读写。
type ProfileService struct {
	db *database.DB
	pw *password.Manager
}

// NewProfileService 构造个人资料服务。
func NewProfileService(db *database.DB, pw *password.Manager) *ProfileService {
	return &ProfileService{db: db, pw: pw}
}

// ProfileData 个人资料。
type ProfileData struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Mobile   string `json:"mobile"`
	Avatar   string `json:"avatar"`
}

// ProfileInput 资料更新入参。修改密码时 OldPassword 必填并校验当前密码。
type ProfileInput struct {
	Nickname    string
	Email       string
	Mobile      string
	Avatar      string
	Password    string
	OldPassword string
}

var (
	profileEmailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	profileMobileRe = regexp.MustCompile(`^1[3-9]\d{9}$`)
)

func profileInvalid(msg string) error { return errs.NewError("profile.invalid", msg) }

// Get 读取当前管理员资料与所属角色组名。
func (s *ProfileService) Get(ctx context.Context, adminID int64) (*ProfileData, []string, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("email",''),
		COALESCE("mobile",''),COALESCE("avatar",'') FROM "admin" WHERE "id"=$1 LIMIT 1`, adminID)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询个人资料失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, nil, dberr.Wrap(err, "查询个人资料失败")
		}
		return nil, nil, errs.NewError("not_found", "未找到管理员")
	}
	var p ProfileData
	if err := rows.Scan(&p.ID, &p.Username, &p.Nickname, &p.Email, &p.Mobile, &p.Avatar); err != nil {
		return nil, nil, dberr.Wrap(err, "读取个人资料失败")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, dberr.Wrap(err, "读取个人资料失败")
	}
	grows, err := s.db.Query(ctx, `SELECT COALESCE(g."name",'') FROM "auth_group" g
		INNER JOIN "auth_group_access" a ON a."group_id"=g."id" WHERE a."admin_id"=$1 ORDER BY g."id"`, adminID)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询角色组失败")
	}
	defer grows.Close()
	groups := make([]string, 0, 4)
	for grows.Next() {
		var name string
		if err := grows.Scan(&name); err != nil {
			return nil, nil, dberr.Wrap(err, "读取角色组失败")
		}
		groups = append(groups, i18n.T(name))
	}
	return &p, groups, grows.Err()
}

// Update 更新个人资料；返回是否修改了密码（调用方据此刷新当前会话 safecode）。
func (s *ProfileService) Update(ctx context.Context, adminID int64, in ProfileInput) (bool, error) {
	in.Nickname = strings.TrimSpace(in.Nickname)
	in.Email = strings.TrimSpace(in.Email)
	in.Mobile = strings.TrimSpace(in.Mobile)
	in.Avatar = strings.TrimSpace(in.Avatar)
	if in.Nickname == "" || len([]rune(in.Nickname)) > 50 {
		return false, profileInvalid("昵称不能为空且不超过50个字符")
	}
	if in.Email == "" || !profileEmailRe.MatchString(in.Email) || len(in.Email) > 100 {
		return false, profileInvalid("邮箱格式不正确")
	}
	if in.Mobile != "" && !profileMobileRe.MatchString(in.Mobile) {
		return false, profileInvalid("手机号格式不正确")
	}
	if len(in.Avatar) > 255 {
		return false, profileInvalid("头像地址过长")
	}
	if in.Password != "" {
		if n := len(in.Password); n < 6 || n > 30 {
			return false, profileInvalid("密码长度必须在6-30位")
		}
		if in.OldPassword == "" {
			return false, profileInvalid("请输入当前密码")
		}
	}
	n, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin" WHERE lower("email")=lower($1) AND "id"<>$2`, in.Email, adminID)
	if err != nil {
		return false, dberr.Wrap(err, "校验邮箱失败")
	}
	if n > 0 {
		return false, profileInvalid("邮箱已存在")
	}
	if in.Mobile != "" {
		n, err = countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin" WHERE "mobile"=$1 AND "id"<>$2`, in.Mobile, adminID)
		if err != nil {
			return false, dberr.Wrap(err, "校验手机号失败")
		}
		if n > 0 {
			return false, profileInvalid("手机号已存在")
		}
	}
	now := time.Now().UTC()
	changed := false
	if in.Password != "" {
		if in.Password == in.OldPassword {
			return false, profileInvalid("新密码不能与当前密码相同")
		}
		oldHash, herr := s.currentPasswordHash(ctx, adminID)
		if herr != nil {
			return false, herr
		}
		if !s.pw.Verify(oldHash, in.OldPassword) {
			return false, profileInvalid("当前密码错误")
		}
		hash, herr := s.pw.Hash(in.Password)
		if herr != nil {
			return false, dberr.Wrap(herr, "密码加密失败")
		}
		if _, err := s.db.Exec(ctx, `UPDATE "admin" SET "nickname"=$1,"email"=$2,"mobile"=$3,"avatar"=$4,"password"=$5,"updatetime"=$6 WHERE "id"=$7`,
			in.Nickname, in.Email, in.Mobile, in.Avatar, hash, now, adminID); err != nil {
			return false, dberr.Wrap(err, "保存个人资料失败")
		}
		changed = true
	} else {
		if _, err := s.db.Exec(ctx, `UPDATE "admin" SET "nickname"=$1,"email"=$2,"mobile"=$3,"avatar"=$4,"updatetime"=$5 WHERE "id"=$6`,
			in.Nickname, in.Email, in.Mobile, in.Avatar, now, adminID); err != nil {
			return false, dberr.Wrap(err, "保存个人资料失败")
		}
	}
	return changed, nil
}

// currentPasswordHash 读取当前管理员密码哈希用于改密前校验。
func (s *ProfileService) currentPasswordHash(ctx context.Context, adminID int64) (string, error) {
	rows, err := s.db.Query(ctx, `SELECT COALESCE("password",'') FROM "admin" WHERE "id"=$1 LIMIT 1`, adminID)
	if err != nil {
		return "", dberr.Wrap(err, "校验当前密码失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", dberr.Wrap(err, "校验当前密码失败")
		}
		return "", profileInvalid("管理员不存在")
	}
	var hash string
	if err := rows.Scan(&hash); err != nil {
		return "", dberr.Wrap(err, "读取当前密码失败")
	}
	if err := rows.Err(); err != nil {
		return "", dberr.Wrap(err, "读取当前密码失败")
	}
	return hash, nil
}
