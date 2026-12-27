package settings

import "time"

// Config 是 API 模块配置（config/api.yaml；env 前缀 RISEGO_API_，嵌套字段用 _ 连接）。
// 会员接口统一使用 Authorization: Bearer <JWT> 认证，不使用 Cookie Session。
type Config struct {
	TokenTTL       time.Duration  `yaml:"token_ttl"`
	DefaultGroupID int64          `yaml:"default_group_id"`
	CheckRateIP    int            `yaml:"check_rate_ip"`
	Login          LoginConfig    `yaml:"login"`
	Register       RegisterConfig `yaml:"register"`
}

// LoginConfig 会员登录限流与失败锁定配置。
type LoginConfig struct {
	FailureRetry bool `yaml:"failure_retry"`
	MaxFailure   int  `yaml:"max_failure"`
	LockHours    int  `yaml:"lock_hours"`
	RateAccount  int  `yaml:"rate_account"`
	RateIP       int  `yaml:"rate_ip"`
}

// RegisterConfig 会员注册限流配置。
type RegisterConfig struct {
	RateIP int `yaml:"rate_ip"`
}

// WithDefaults 补齐零值；bool 开关以 config/api.yaml 显式配置为准。
func (c Config) WithDefaults() Config {
	if c.TokenTTL <= 0 {
		c.TokenTTL = 24 * time.Hour
	}
	if c.DefaultGroupID <= 0 {
		c.DefaultGroupID = 1
	}
	if c.Login.MaxFailure <= 0 {
		c.Login.MaxFailure = 10
	}
	if c.Login.LockHours <= 0 {
		c.Login.LockHours = 24
	}
	if c.Login.RateAccount <= 0 {
		c.Login.RateAccount = 10
	}
	if c.Login.RateIP <= 0 {
		c.Login.RateIP = 30
	}
	if c.Register.RateIP <= 0 {
		c.Register.RateIP = 20
	}
	if c.CheckRateIP <= 0 {
		c.CheckRateIP = 10
	}
	return c
}
