// Package service 提供跨模块共享的会员域服务（API 与后台共用）。
package service

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

// UserService 会员资料读写与余额/积分调整。
type UserService struct {
	db *database.DB
	pw *password.Manager
}

// NewUserService 构造会员服务。
func NewUserService(db *database.DB, pw *password.Manager) *UserService {
	return &UserService{db: db, pw: pw}
}

var (
	userEmailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	userMobileRe = regexp.MustCompile(`^1[3-9]\d{9}$`)
	userMoneyRe  = regexp.MustCompile(`^-?\d+(\.\d{1,2})?$`)
	userDateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

const (
	// users.money / user_money_log.money 为 NUMERIC(10,2)：最大 99999999.99。
	maxUserMoney = "99999999.99"
	// users.score / user_score_log.* 为 INTEGER（int4）；loginfailure 为 SMALLINT（int2）。
	maxInt32Value  = int64(2147483647)
	minInt32Value  = int64(-2147483648)
	maxSmallIntVal = int64(32767)
	minSmallIntVal = int64(-32768)
)

func parseMaxUserMoney() decimal.Decimal {
	d, _ := decimal.NewFromString(maxUserMoney)
	return d
}

func checkUserMoneyBounds(d decimal.Decimal) error {
	if d.GreaterThan(parseMaxUserMoney()) {
		return userInvalid("余额不能超过 " + maxUserMoney)
	}
	return nil
}

func checkUserScoreBounds(score int64) error {
	if score > maxInt32Value || score < minInt32Value {
		return userInvalid("积分超出允许范围")
	}
	return nil
}

func userInvalid(msg string) error { return errs.NewError("user.invalid", msg) }

// uniqueUserConflict 将 PostgreSQL 唯一约束冲突映射为业务错误；非唯一冲突返回 nil。
func uniqueUserConflict(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "users_username_lower_key":
		return userInvalid("用户名已存在")
	case "users_email_lower_key":
		return userInvalid("邮箱已存在")
	case "users_mobile_unique_key":
		return userInvalid("手机号已存在")
	default:
		return userInvalid("用户名、邮箱或手机号已存在")
	}
}

func userLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

// FormatMoney 规范金额为两位小数字符串。
func FormatMoney(v string) string {
	d, err := decimal.NewFromString(strings.TrimSpace(v))
	if err != nil {
		return v
	}
	return d.StringFixed(2)
}

func parseMoneyStrict(s string, allowNegative bool) (decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, nil
	}
	if !userMoneyRe.MatchString(s) {
		return decimal.Zero, userInvalid("金额格式不正确（最多两位小数）")
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, userInvalid("金额格式不正确")
	}
	if !allowNegative && d.IsNegative() {
		return decimal.Zero, userInvalid("金额不能为负数")
	}
	return d, nil
}

func parseOptionalTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		t := time.Unix(n, 0).In(userLoc())
		return &t, nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, userLoc()); err == nil {
			return &t, nil
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		lt := t.In(userLoc())
		return &lt, nil
	}
	return nil, userInvalid("时间格式不正确: " + s)
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(userLoc()).Format("2006-01-02 15:04:05")
}

func unixOrNilPub(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

var userListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"group_id":   {Kind: query.KindInt},
	"username":   {Kind: query.KindText},
	"nickname":   {Kind: query.KindText},
	"email":      {Kind: query.KindText},
	"mobile":     {Kind: query.KindText},
	"status":     {Kind: query.KindText},
	"level":      {Kind: query.KindInt},
	"score":      {Kind: query.KindInt},
	"gender":     {Kind: query.KindInt},
	"logintime":  {Kind: query.KindTime},
	"jointime":   {Kind: query.KindTime},
	"prevtime":   {Kind: query.KindTime},
	"createtime": {Kind: query.KindTime},
}

// UserListResult 会员分页列表。
type UserListResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

func (s *UserService) groupNames(ctx context.Context) (map[int64]string, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",'') FROM "user_group"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// List 分页查询会员。
func (s *UserService) List(ctx context.Context, p query.Params) (*UserListResult, error) {
	sql, err := query.Build(p, userListFields, []string{"username", "nickname", "id"}, "id", "desc")
	if err != nil {
		return nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	tr, err := s.db.Query(ctx, `SELECT count(*)::bigint FROM "users"`+where, sql.Args...)
	if err != nil {
		return nil, dberr.Wrap(err, "统计会员失败")
	}
	var total int64
	if tr.Next() {
		if err := tr.Scan(&total); err != nil {
			tr.Close()
			return nil, dberr.Wrap(err, "读取会员数量失败")
		}
	}
	tr.Close()
	if err := tr.Err(); err != nil {
		return nil, err
	}

	args := append([]any{}, sql.Args...)
	lp := commonAddArg(&args, sql.Limit)
	op := commonAddArg(&args, sql.Offset)
	// 先取完会员组映射再查询分页结果，避免结果集未关闭时再占用第二条连接。
	groups, _ := s.groupNames(ctx)
	rows, err := s.db.Query(ctx, `SELECT "id","group_id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("email",''),
		COALESCE("mobile",''),COALESCE("avatar",''),"level","gender",COALESCE("money",0)::text,"score","successions","maxsuccessions",
		"logintime","prevtime",COALESCE("loginip",''),"jointime",COALESCE("joinip",''),"loginfailure",COALESCE("status",'normal')
		FROM "users"`+where+` ORDER BY `+sql.OrderBy+`, "id" DESC LIMIT `+lp+` OFFSET `+op, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询会员失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		var id, groupID int64
		var username, nickname, email, mobile, avatar, money, loginIP, joinIP, status string
		var level, gender, score, successions, maxSuccessions, logFailure int
		var loginTime, prevTime, joinTime *time.Time
		if err := rows.Scan(&id, &groupID, &username, &nickname, &email, &mobile, &avatar, &level, &gender, &money,
			&score, &successions, &maxSuccessions, &loginTime, &prevTime, &loginIP, &joinTime, &joinIP, &logFailure, &status); err != nil {
			return nil, dberr.Wrap(err, "读取会员失败")
		}
		out = append(out, map[string]any{
			"id": id, "group_id": groupID, "group_name": groups[groupID], "username": username, "nickname": nickname,
			"email": email, "mobile": mobile, "avatar": avatar, "level": level, "gender": gender, "money": FormatMoney(money),
			"score": score, "successions": successions, "maxsuccessions": maxSuccessions, "logintime": unixOrNilPub(loginTime),
			"prevtime": unixOrNilPub(prevTime), "loginip": loginIP, "jointime": unixOrNilPub(joinTime), "joinip": joinIP,
			"loginfailure": logFailure, "status": status,
		})
	}
	return &UserListResult{Total: total, Rows: out}, rows.Err()
}

// EditGet 返回会员编辑数据与会员组清单。
func (s *UserService) EditGet(ctx context.Context, id int64) (map[string]any, []map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","group_id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("email",''),
		COALESCE("mobile",''),COALESCE("avatar",''),"level","gender","birthday",COALESCE("bio",''),COALESCE("money",0)::text,"score",
		"successions","maxsuccessions","prevtime","logintime",COALESCE("loginip",''),"loginfailure",COALESCE("joinip",''),"jointime",
		COALESCE("status",'normal') FROM "users" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询会员失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, nil, dberr.Wrap(err, "查询会员失败")
		}
		return nil, nil, errs.NewError("not_found", "未找到记录")
	}
	var rid, groupID int64
	var username, nickname, email, mobile, avatar, bio, money, loginIP, joinIP, status string
	var level, gender, score, successions, maxSuccessions, logFailure int
	var birthday *time.Time
	var prevTime, loginTime, joinTime *time.Time
	if err := rows.Scan(&rid, &groupID, &username, &nickname, &email, &mobile, &avatar, &level, &gender, &birthday, &bio,
		&money, &score, &successions, &maxSuccessions, &prevTime, &loginTime, &loginIP, &logFailure, &joinIP, &joinTime, &status); err != nil {
		return nil, nil, dberr.Wrap(err, "读取会员失败")
	}
	birthdayStr := ""
	if birthday != nil {
		birthdayStr = birthday.In(userLoc()).Format("2006-01-02")
	}
	row := map[string]any{
		"id": rid, "group_id": groupID, "username": username, "nickname": nickname, "email": email, "mobile": mobile,
		"avatar": avatar, "level": level, "gender": gender, "birthday": birthdayStr, "bio": bio, "money": FormatMoney(money),
		"score": score, "successions": successions, "maxsuccessions": maxSuccessions, "prevtime": formatOptionalTime(prevTime),
		"logintime": formatOptionalTime(loginTime), "loginip": loginIP, "loginfailure": logFailure, "joinip": joinIP,
		"jointime": formatOptionalTime(joinTime), "status": status,
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, dberr.Wrap(err, "读取会员失败")
	}
	grows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",'') FROM "user_group" ORDER BY "id" ASC`)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询会员组失败")
	}
	defer grows.Close()
	groups := make([]map[string]any, 0, 8)
	for grows.Next() {
		var gid int64
		var name string
		if err := grows.Scan(&gid, &name); err != nil {
			return nil, nil, dberr.Wrap(err, "读取会员组失败")
		}
		groups = append(groups, map[string]any{"id": gid, "name": name})
	}
	return row, groups, grows.Err()
}

// UserEditInput 会员编辑入参（对齐 FastAdmin 编辑视图字段）。
type UserEditInput struct {
	GroupID        int64
	Username       string
	Nickname       string
	Password       string
	Email          string
	Mobile         string
	Avatar         string
	Level          int
	Gender         int
	Birthday       string
	Bio            string
	Money          string
	Score          int
	Successions    int
	MaxSuccessions int
	PrevTime       string
	LoginTime      string
	LoginIP        string
	LogFailure     int
	JoinIP         string
	JoinTime       string
	Status         string
}

// EditSave 保存会员资料；money/score 变化时同事务补写变动日志。
func (s *UserService) EditSave(ctx context.Context, id int64, in UserEditInput) error {
	in.Username = strings.TrimSpace(in.Username)
	in.Nickname = strings.TrimSpace(in.Nickname)
	in.Email = strings.TrimSpace(in.Email)
	in.Mobile = strings.TrimSpace(in.Mobile)
	in.Avatar = strings.TrimSpace(in.Avatar)
	in.Bio = strings.TrimSpace(in.Bio)
	in.Birthday = strings.TrimSpace(in.Birthday)
	in.LoginIP = strings.TrimSpace(in.LoginIP)
	in.JoinIP = strings.TrimSpace(in.JoinIP)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return userInvalid("状态非法")
	}
	if in.GroupID <= 0 {
		return userInvalid("请选择会员组")
	}
	if gn, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "user_group" WHERE "id"=$1`, in.GroupID); err != nil {
		return dberr.Wrap(err, "校验会员组失败")
	} else if gn == 0 {
		return userInvalid("会员组不存在")
	}
	if n := len([]rune(in.Username)); n < 1 || n > 32 {
		return userInvalid("用户名不能为空且不超过32个字符")
	}
	if n := len([]rune(in.Nickname)); n < 1 || n > 50 {
		return userInvalid("昵称不能为空且不超过50个字符")
	}
	if in.Email == "" || !userEmailRe.MatchString(in.Email) || len(in.Email) > 100 {
		return userInvalid("邮箱格式不正确")
	}
	if in.Mobile != "" && !userMobileRe.MatchString(in.Mobile) {
		return userInvalid("手机号格式不正确")
	}
	if in.Password != "" {
		if n := len(in.Password); n < 6 || n > 30 {
			return userInvalid("密码长度必须在6-30位")
		}
	}
	if in.Level < 0 || in.Gender < 0 || in.Gender > 2 || in.Score < 0 || in.Successions < 0 ||
		in.MaxSuccessions < 0 || in.LogFailure < 0 {
		return userInvalid("数值字段不能为负数或非法")
	}
	if err := checkUserScoreBounds(int64(in.Score)); err != nil {
		return err
	}
	if int64(in.Level) > maxSmallIntVal || int64(in.LogFailure) > maxSmallIntVal ||
		int64(in.Successions) > maxInt32Value || int64(in.MaxSuccessions) > maxInt32Value {
		return userInvalid("数值字段超出允许范围")
	}
	if len(in.Avatar) > 255 || len([]rune(in.Bio)) > 100 || len(in.LoginIP) > 50 || len(in.JoinIP) > 50 {
		return userInvalid("字段长度超出限制")
	}
	newMoney, err := parseMoneyStrict(in.Money, false)
	if err != nil {
		return err
	}
	if err := checkUserMoneyBounds(newMoney.Round(2)); err != nil {
		return err
	}
	var birthdayVal *time.Time
	if in.Birthday != "" {
		if !userDateRe.MatchString(in.Birthday) {
			return userInvalid("生日格式应为 YYYY-MM-DD")
		}
		t, perr := time.ParseInLocation("2006-01-02", in.Birthday, userLoc())
		if perr != nil {
			return userInvalid("生日格式不正确")
		}
		birthdayVal = &t
	}
	prevTime, err := parseOptionalTime(in.PrevTime)
	if err != nil {
		return err
	}
	loginTime, err := parseOptionalTime(in.LoginTime)
	if err != nil {
		return err
	}
	joinTime, err := parseOptionalTime(in.JoinTime)
	if err != nil {
		return err
	}
	// 唯一性校验（大小写不敏感）
	if n, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "users" WHERE lower("username")=lower($1) AND "id"<>$2`, in.Username, id); err != nil {
		return dberr.Wrap(err, "校验用户名失败")
	} else if n > 0 {
		return userInvalid("用户名已存在")
	}
	if n, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "users" WHERE lower("email")=lower($1) AND "id"<>$2`, in.Email, id); err != nil {
		return dberr.Wrap(err, "校验邮箱失败")
	} else if n > 0 {
		return userInvalid("邮箱已存在")
	}
	if in.Mobile != "" {
		if n, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "users" WHERE "mobile"=$1 AND "id"<>$2`, in.Mobile, id); err != nil {
			return dberr.Wrap(err, "校验手机号失败")
		} else if n > 0 {
			return userInvalid("手机号已存在")
		}
	}
	hash := ""
	if in.Password != "" {
		hash, err = s.pw.Hash(in.Password)
		if err != nil {
			return dberr.Wrap(err, "密码加密失败")
		}
	}

	now := time.Now().UTC()
	return s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		// 锁定会员行，读取调整前余额/积分用于补写日志
		lockRows, err := tx.Query(ctx, `SELECT COALESCE("money",0)::text,"score" FROM "users" WHERE "id"=$1 FOR UPDATE`, id)
		if err != nil {
			return dberr.Wrap(err, "锁定会员失败")
		}
		if !lockRows.Next() {
			iterErr := lockRows.Err()
			lockRows.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "锁定会员失败")
			}
			return errs.NewError("not_found", "未找到记录")
		}
		var beforeMoneyStr string
		var beforeScore int
		if err := lockRows.Scan(&beforeMoneyStr, &beforeScore); err != nil {
			lockRows.Close()
			return dberr.Wrap(err, "读取会员余额失败")
		}
		iterErr := lockRows.Err()
		lockRows.Close()
		if iterErr != nil {
			return dberr.Wrap(iterErr, "读取会员余额失败")
		}
		beforeMoney, _ := decimal.NewFromString(beforeMoneyStr)

		if hash != "" {
			_, err = tx.Exec(ctx, `UPDATE "users" SET "group_id"=$1,"username"=$2,"nickname"=$3,"password"=$4,"email"=$5,"mobile"=$6,
				"avatar"=$7,"level"=$8,"gender"=$9,"birthday"=$10,"bio"=$11,"money"=$12,"score"=$13,"successions"=$14,
				"maxsuccessions"=$15,"prevtime"=$16,"logintime"=$17,"loginip"=$18,"loginfailure"=$19,"joinip"=$20,"jointime"=$21,
				"status"=$22,"updatetime"=$23 WHERE "id"=$24`,
				in.GroupID, in.Username, in.Nickname, hash, in.Email, in.Mobile, in.Avatar, in.Level, in.Gender, birthdayVal,
				in.Bio, newMoney.StringFixed(2), in.Score, in.Successions, in.MaxSuccessions, prevTime, loginTime, in.LoginIP,
				in.LogFailure, in.JoinIP, joinTime, in.Status, now, id)
		} else {
			_, err = tx.Exec(ctx, `UPDATE "users" SET "group_id"=$1,"username"=$2,"nickname"=$3,"email"=$4,"mobile"=$5,
				"avatar"=$6,"level"=$7,"gender"=$8,"birthday"=$9,"bio"=$10,"money"=$11,"score"=$12,"successions"=$13,
				"maxsuccessions"=$14,"prevtime"=$15,"logintime"=$16,"loginip"=$17,"loginfailure"=$18,"joinip"=$19,"jointime"=$20,
				"status"=$21,"updatetime"=$22 WHERE "id"=$23`,
				in.GroupID, in.Username, in.Nickname, in.Email, in.Mobile, in.Avatar, in.Level, in.Gender, birthdayVal,
				in.Bio, newMoney.StringFixed(2), in.Score, in.Successions, in.MaxSuccessions, prevTime, loginTime, in.LoginIP,
				in.LogFailure, in.JoinIP, joinTime, in.Status, now, id)
		}
		if err != nil {
			if conflict := uniqueUserConflict(err); conflict != nil {
				return conflict
			}
			return dberr.Wrap(err, "保存会员失败")
		}
		newMoney = newMoney.Round(2)
		if !newMoney.Equal(beforeMoney) {
			if _, err := tx.Exec(ctx, `INSERT INTO "user_money_log" ("user_id","money","before","after","memo","createtime")
				VALUES ($1,$2,$3,$4,$5,$6)`, id, newMoney.Sub(beforeMoney).StringFixed(2), beforeMoney.StringFixed(2),
				newMoney.StringFixed(2), "编辑会员资料", now); err != nil {
				return dberr.Wrap(err, "写入余额变动日志失败")
			}
		}
		if in.Score != beforeScore {
			if _, err := tx.Exec(ctx, `INSERT INTO "user_score_log" ("user_id","score","before","after","memo","createtime")
				VALUES ($1,$2,$3,$4,$5,$6)`, id, in.Score-beforeScore, beforeScore, in.Score, "编辑会员资料", now); err != nil {
				return dberr.Wrap(err, "写入积分变动日志失败")
			}
		}
		return nil
	})
}

// Del 删除会员（余额/积分日志保留历史）。
func (s *UserService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "users" WHERE "id" = ANY($1::bigint[])`, ids)
	if err != nil {
		return 0, dberr.Wrap(err, "删除会员失败")
	}
	return r.RowsAffected(), nil
}

// Multi 批量更新会员状态（仅 normal|hidden）。
func (s *UserService) Multi(ctx context.Context, ids []int64, status string) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	status = strings.TrimSpace(status)
	if status != "normal" && status != "hidden" {
		return 0, userInvalid("状态非法")
	}
	r, err := s.db.Exec(ctx, `UPDATE "users" SET "status"=$1,"updatetime"=$2 WHERE "id" = ANY($3::bigint[])`, status, time.Now().UTC(), ids)
	if err != nil {
		return 0, dberr.Wrap(err, "批量更新会员失败")
	}
	return r.RowsAffected(), nil
}

// AdjustInput 余额/积分调整入参（money 为字符串金额增量，score 为整数积分增量）。
type AdjustInput struct {
	UserID     int64
	MoneyDelta string
	ScoreDelta int64
	Memo       string
}

// AdjustResult 调整结果。
type AdjustResult struct {
	ID         int64  `json:"id"`
	Money      string `json:"money"`
	Score      int64  `json:"score"`
	MoneyLogID int64  `json:"money_log_id"`
	ScoreLogID int64  `json:"score_log_id"`
}

// Adjust 事务内调整余额/积分：行锁 → decimal 计算 → 校验非负 → 更新 → 写变动日志；任一步失败整体回滚。
func (s *UserService) Adjust(ctx context.Context, in AdjustInput) (*AdjustResult, error) {
	if in.UserID <= 0 {
		return nil, errs.NewError("invalid_argument", "参数错误")
	}
	in.Memo = strings.TrimSpace(in.Memo)
	if len([]rune(in.Memo)) > 255 {
		return nil, userInvalid("备注不能超过255个字符")
	}
	moneyDelta, err := parseMoneyStrict(in.MoneyDelta, true)
	if err != nil {
		return nil, err
	}
	if moneyDelta.IsZero() && in.ScoreDelta == 0 {
		return nil, userInvalid("请填写调整金额或积分")
	}
	now := time.Now().UTC()
	out := &AdjustResult{ID: in.UserID}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		rows, err := tx.Query(ctx, `SELECT COALESCE("money",0)::text,"score" FROM "users" WHERE "id"=$1 FOR UPDATE`, in.UserID)
		if err != nil {
			return dberr.Wrap(err, "锁定会员失败")
		}
		if !rows.Next() {
			iterErr := rows.Err()
			rows.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "锁定会员失败")
			}
			return errs.NewError("not_found", "会员不存在")
		}
		var beforeMoneyStr string
		var beforeScore int64
		if err := rows.Scan(&beforeMoneyStr, &beforeScore); err != nil {
			rows.Close()
			return dberr.Wrap(err, "读取会员余额失败")
		}
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return dberr.Wrap(iterErr, "读取会员余额失败")
		}
		beforeMoney, err := decimal.NewFromString(strings.TrimSpace(beforeMoneyStr))
		if err != nil {
			return errs.NewError("internal_error", "会员余额数据异常")
		}
		afterMoney := beforeMoney.Add(moneyDelta).Round(2)
		if afterMoney.IsNegative() {
			return userInvalid("调整后余额不能为负数")
		}
		if err := checkUserMoneyBounds(afterMoney); err != nil {
			return err
		}
		if in.ScoreDelta > maxInt32Value || in.ScoreDelta < minInt32Value {
			return userInvalid("积分调整值超出允许范围")
		}
		afterScore := beforeScore + in.ScoreDelta
		if afterScore < 0 {
			return userInvalid("调整后积分不能为负数")
		}
		if err := checkUserScoreBounds(afterScore); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE "users" SET "money"=$1,"score"=$2,"updatetime"=$3 WHERE "id"=$4`,
			afterMoney.StringFixed(2), afterScore, now, in.UserID); err != nil {
			return dberr.Wrap(err, "更新会员余额失败")
		}
		if !moneyDelta.IsZero() {
			lr, err := tx.Query(ctx, `INSERT INTO "user_money_log" ("user_id","money","before","after","memo","createtime")
				VALUES ($1,$2,$3,$4,$5,$6) RETURNING "id"`, in.UserID, moneyDelta.StringFixed(2), beforeMoney.StringFixed(2),
				afterMoney.StringFixed(2), in.Memo, now)
			if err != nil {
				return dberr.Wrap(err, "写入余额变动日志失败")
			}
			if lr.Next() {
				if err := lr.Scan(&out.MoneyLogID); err != nil {
					lr.Close()
					return dberr.Wrap(err, "读取余额日志 ID 失败")
				}
			}
			iterErr := lr.Err()
			lr.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "写入余额变动日志失败")
			}
		}
		if in.ScoreDelta != 0 {
			lr, err := tx.Query(ctx, `INSERT INTO "user_score_log" ("user_id","score","before","after","memo","createtime")
				VALUES ($1,$2,$3,$4,$5,$6) RETURNING "id"`, in.UserID, in.ScoreDelta, beforeScore, afterScore, in.Memo, now)
			if err != nil {
				return dberr.Wrap(err, "写入积分变动日志失败")
			}
			if lr.Next() {
				if err := lr.Scan(&out.ScoreLogID); err != nil {
					lr.Close()
					return dberr.Wrap(err, "读取积分日志 ID 失败")
				}
			}
			iterErr := lr.Err()
			lr.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "写入积分变动日志失败")
			}
		}
		out.Money = afterMoney.StringFixed(2)
		out.Score = afterScore
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SelectPage 会员远程搜索（keyField 支持 id/username/nickname）。
func (s *UserService) SelectPage(ctx context.Context, keyField, keyValue string, page, limit int) (int64, []map[string]any, error) {
	switch keyField {
	case "id", "username", "nickname":
	default:
		keyField = "username"
	}
	if page <= 0 {
		page = 1
	}
	limit = query.NormalizeLimit(limit)
	where := ""
	args := make([]any, 0, 3)
	if kw := strings.TrimSpace(keyValue); kw != "" {
		if keyField == "id" {
			if n, err := strconv.ParseInt(kw, 10, 64); err == nil {
				where = ` WHERE "id" = ` + commonAddArg(&args, n)
			} else {
				where = " WHERE FALSE"
			}
		} else {
			ph := commonAddArg(&args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw)+"%")
			where = ` WHERE (COALESCE("username",'') ILIKE ` + ph + ` ESCAPE '\' OR COALESCE("nickname",'') ILIKE ` + ph + ` ESCAPE '\')`
		}
	}
	total, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "users"`+where, args...)
	if err != nil {
		return 0, nil, err
	}
	qargs := append([]any{}, args...)
	lp := commonAddArg(&qargs, limit)
	op := commonAddArg(&qargs, (page-1)*limit)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("avatar",'') FROM "users"`+
		where+` ORDER BY "id" ASC LIMIT `+lp+` OFFSET `+op, qargs...)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id int64
		var username, nickname, avatar string
		if err := rows.Scan(&id, &username, &nickname, &avatar); err != nil {
			return 0, nil, err
		}
		out = append(out, map[string]any{"id": id, "username": username, "nickname": nickname, "avatar": avatar})
	}
	return total, out, rows.Err()
}

// 公共小工具（避免与 app/admin/service 包内未导出函数冲突）。
func commonAddArg(args *[]any, v any) string {
	*args = append(*args, v)
	return "$" + strconv.Itoa(len(*args))
}

func commonCount(ctx context.Context, db *database.DB, sql string, args ...any) (int64, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}
