package model

import "time"

// Admin 管理员（表 admin）。
type Admin struct {
	ID           int64
	Username     string
	Nickname     string
	Password     string
	Avatar       string
	Email        string
	Mobile       string
	LoginFailure int
	LoginTime    *time.Time
	LoginIP      string
	CreateTime   *time.Time
	UpdateTime   *time.Time
	Token        string
	Status       string
}

// AuthRule 权限规则/菜单节点（表 auth_rule）。
type AuthRule struct {
	ID        int64   `json:"id"`
	Type      string  `json:"type"`
	PID       int64   `json:"pid"`
	Name      string  `json:"name"`
	Title     string  `json:"title"`
	Icon      string  `json:"icon"`
	URL       string  `json:"url"`
	Condition string  `json:"condition"`
	Remark    string  `json:"remark"`
	IsMenu    int     `json:"ismenu"`
	MenuType  *string `json:"menutype"`
	Extend    string  `json:"extend"`
	Py        string  `json:"py"`
	Pinyin    string  `json:"pinyin"`
	Weigh     int     `json:"weigh"`
	Status    string  `json:"status"`
}

// AuthGroup 角色组（表 auth_group）。
type AuthGroup struct {
	ID     int64
	PID    int64
	Name   string
	Rules  string
	Status string
}

// ConfigItem 系统配置项（表 config）。
type ConfigItem struct {
	ID       int64
	Name     string
	GroupKey string
	Title    string
	Tip      string
	Type     string
	Visible  string
	Value    string
	Content  string
	Rule     string
	Extend   string
	Setting  string
}

// AdminLog 管理员日志（表 admin_log）。
type AdminLog struct {
	ID         int64
	AdminID    int64
	Username   string
	URL        string
	Title      string
	Content    string
	IP         string
	UserAgent  string
	CreateTime time.Time
}
