package settings

import (
	"strings"
	"time"
)

// Config 是 config/admin.yaml 的类型化配置（bootstrap 通过 config.Load[admin.Config]("admin") 加载）。
// 环境变量覆盖前缀为 RISEGO_ADMIN_，按 Go 字段名整体大写、嵌套结构体用 _ 连接
// （如 RISEGO_ADMIN_LOGIN_CAPTCHA=false、RISEGO_ADMIN_LOGIN_IPCHECK=false；不按 YAML 键名转换）。
type Config struct {
	SessionCookieName      string        `yaml:"session_cookie_name"`
	SessionIdleTimeout     time.Duration `yaml:"session_idle_timeout"`
	SessionAbsoluteTimeout time.Duration `yaml:"session_absolute_timeout"`
	SessionInsecure        bool          `yaml:"session_insecure"`
	AppDebug               bool          `yaml:"app_debug"`
	Login                  LoginConfig   `yaml:"login"`
	Layout                 LayoutConfig  `yaml:"layout"`
	Upload                 UploadConfig  `yaml:"upload"`
}

// UploadConfig 上传相关配置（config/admin.yaml 的 upload 段）。
type UploadConfig struct {
	MaxSize   int64  `yaml:"maxsize"`   // 单文件大小上限（字节）
	Mimetype  string `yaml:"mimetype"`  // 允许的扩展名（逗号分隔）
	Chunking  bool   `yaml:"chunking"`  // 是否启用分片上传
	ChunkSize int64  `yaml:"chunksize"` // 分片大小（字节）
}

// LoginConfig 登录相关开关（默认值见 config/admin.yaml）。
type LoginConfig struct {
	Captcha      bool `yaml:"captcha"`
	FailureRetry bool `yaml:"failure_retry"`
	Unique       bool `yaml:"unique"`
	IPCheck      bool `yaml:"ip_check"`
	KeepHours    int  `yaml:"keep_hours"`
	MaxFailure   int  `yaml:"max_failure"`
	RateAccount  int  `yaml:"rate_account"` // 每分钟单账号+IP 登录尝试上限
	RateIP       int  `yaml:"rate_ip"`      // 每分钟单 IP 登录尝试上限
}

// LayoutConfig 后台布局默认值（前端可覆盖并持久化）。
type LayoutConfig struct {
	Skin        string `yaml:"skin"`
	MultipleNav bool   `yaml:"multiple_nav"`
	MultipleTab bool   `yaml:"multiple_tab"`
	ShowSubmenu bool   `yaml:"show_submenu"`
	Breadcrumb  bool   `yaml:"breadcrumb"`
}

// WithDefaults 补齐零值；bool 项以 config/admin.yaml 显式配置为准。
func (c Config) WithDefaults() Config {
	if c.SessionCookieName == "" {
		c.SessionCookieName = "fastadmin_session"
	}
	if c.SessionIdleTimeout <= 0 {
		c.SessionIdleTimeout = 30 * time.Minute
	}
	if c.SessionAbsoluteTimeout <= 0 {
		c.SessionAbsoluteTimeout = 24 * time.Hour
	}
	if c.Login.KeepHours <= 0 {
		c.Login.KeepHours = 24
	}
	if c.Login.MaxFailure <= 0 {
		c.Login.MaxFailure = 10
	}
	if c.Login.RateAccount <= 0 {
		c.Login.RateAccount = 10
	}
	if c.Login.RateIP <= 0 {
		c.Login.RateIP = 30
	}
	if c.Layout.Skin == "" {
		c.Layout.Skin = "skin-black-blue"
	}
	if c.Upload.MaxSize <= 0 {
		c.Upload.MaxSize = 10 << 20
	}
	if c.Upload.ChunkSize <= 0 {
		c.Upload.ChunkSize = 2 << 20
	}
	if c.Upload.Mimetype == "" {
		c.Upload.Mimetype = "jpg,png,bmp,jpeg,gif,webp,zip,rar,wav,mp4,mp3,webm"
	}
	return c
}

// AllowedExts 返回允许上传的扩展名集合（小写）。
func (u UploadConfig) AllowedExts() map[string]bool {
	out := map[string]bool{}
	for _, p := range strings.Split(u.Mimetype, ",") {
		p = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(p, ".")))
		if p != "" {
			out[p] = true
		}
	}
	return out
}

// CookieSecure 会话 Cookie 是否带 Secure（本地 HTTP 开发关闭）。
func (c Config) CookieSecure() bool {
	return !c.SessionInsecure
}
