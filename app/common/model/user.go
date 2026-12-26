// Package model 定义跨模块共享的会员域模型（后续 app/api 与 app/admin 共用）。
package model

import "time"

// User 会员（表 users）。
type User struct {
	ID             int64
	GroupID        int64
	Username       string
	Nickname       string
	Password       string
	Email          string
	Mobile         string
	Avatar         string
	Level          int16
	Gender         int16
	Birthday       *time.Time
	Bio            string
	Money          string
	Score          int
	Successions    int
	MaxSuccessions int
	PrevTime       *time.Time
	LoginTime      *time.Time
	LoginIP        string
	LoginFailure   int16
	LoginFailTime  *time.Time
	JoinIP         string
	JoinTime       *time.Time
	CreateTime     *time.Time
	UpdateTime     *time.Time
	Status         string
	Verification   string
}

// TableName 返回 users 表名。
func (User) TableName() string { return "users" }

// UserGroup 会员组（表 user_group）。
type UserGroup struct {
	ID         int64
	Name       string
	Rules      string
	CreateTime *time.Time
	UpdateTime *time.Time
	Status     string
}

// TableName 返回 user_group 表名。
func (UserGroup) TableName() string { return "user_group" }

// UserRule 会员规则（表 user_rule）。
type UserRule struct {
	ID         int64
	PID        *int64
	Name       string
	Title      string
	Remark     string
	IsMenu     *int16
	CreateTime *time.Time
	UpdateTime *time.Time
	Weigh      int
	Status     string
}

// TableName 返回 user_rule 表名。
func (UserRule) TableName() string { return "user_rule" }

// UserMoneyLog 会员余额流水（表 user_money_log）。
type UserMoneyLog struct {
	ID         int64
	UserID     int64
	Money      string
	Before     string
	After      string
	Memo       string
	CreateTime *time.Time
}

// TableName 返回 user_money_log 表名。
func (UserMoneyLog) TableName() string { return "user_money_log" }

// UserScoreLog 会员积分流水（表 user_score_log）。
type UserScoreLog struct {
	ID         int64
	UserID     int64
	Score      int
	Before     int
	After      int
	Memo       string
	CreateTime *time.Time
}

// TableName 返回 user_score_log 表名。
func (UserScoreLog) TableName() string { return "user_score_log" }
