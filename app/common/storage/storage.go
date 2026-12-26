// Package storage 是应用层对象存储装配：按配置选择本地目录或 S3 兼容对象存储驱动。
// 底层复用 RiseGo 的 storage.Store 抽象；local 驱动来自框架核心，
// s3 驱动来自独立模块 github.com/baibanser/risego/storage/s3。
// S3 凭证不落在配置结构中，统一走 AWS 默认链（环境变量 / IRSA / 实例角色）。
package storage

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	s3driver "github.com/baibanser/risego/storage/s3"
	"github.com/baibanser/risego/v2/errs"
	risegostorage "github.com/baibanser/risego/v2/storage"
	"github.com/baibanser/risego/v2/storage/local"
)

// 支持的存储驱动名（与 attachment.storage 记录值一致）。
const (
	DriverLocal = "local"
	DriverS3    = "s3"
)

// Config 对象存储配置（全局共享，前台/后台/API 模块统一使用）。
// 来自 config/storage.yaml（config.Load[Config]("storage")），环境变量覆盖前缀 RISEGO_STORAGE_；
// 也可在测试/装配代码中直接构造。
type Config struct {
	Driver    string   `yaml:"driver"`       // local（默认）| s3
	LocalRoot string   `yaml:"-" config:"-"` // 运行时本地驱动根目录（默认 storage/uploads；不写入 YAML/环境变量）
	S3        S3Config `yaml:"s3"`
}

// S3Config S3 兼容对象存储配置（config/storage.yaml 的 s3 段）。
// 凭证不落在配置结构中，统一走 AWS 默认链（环境变量 / IRSA / 实例角色）。
type S3Config struct {
	Bucket        string        `yaml:"bucket"`          // 必填（driver=s3）：存储桶名
	Region        string        `yaml:"region"`          // 可选：区域，空则按 SDK 默认链
	Endpoint      string        `yaml:"endpoint"`        // 可选：MinIO/R2 等兼容端点
	Prefix        string        `yaml:"prefix"`          // 可选：对象键前缀
	PathStyle     bool          `yaml:"path_style"`      // 兼容服务（MinIO 等）通常需要 true
	PublicBaseURL string        `yaml:"public_base_url"` // 可选：公网/CDN 基础地址；空则预签名
	URLExpiry     time.Duration `yaml:"url_expiry"`      // 预签名有效期（默认 15m）
}

// WithDefaults 归一化驱动名并补齐默认值（driver=local、local_root=storage/uploads、url_expiry=15m）。
func (c Config) WithDefaults() Config {
	c.Driver = strings.ToLower(strings.TrimSpace(c.Driver))
	if c.Driver == "" {
		c.Driver = DriverLocal
	}
	if strings.TrimSpace(c.LocalRoot) == "" {
		c.LocalRoot = "storage/uploads"
	}
	if c.S3.URLExpiry <= 0 {
		c.S3.URLExpiry = 15 * time.Minute
	}
	return c
}

// Provider 持有当前生效驱动与按驱动名索引的存储实例。
// 同时保留 local 与已配置的 s3 实例，便于按 attachment.storage 清理历史文件。
type Provider struct {
	driver          string
	active          risegostorage.Store
	stores          map[string]risegostorage.Store
	s3PublicBaseURL string
	s3Prefix        string
}

// New 按配置构造存储提供者。driver=s3 时要求配置 bucket 且能完成驱动初始化，
// 否则返回错误（启动期失败，不静默降级为本地存储）。
func New(ctx context.Context, cfg Config) (*Provider, error) {
	cfg = cfg.WithDefaults()
	driver := cfg.Driver
	switch driver {
	case DriverLocal, DriverS3:
	default:
		return nil, errs.NewError("invalid_argument",
			"storage: 不支持的存储驱动 "+cfg.Driver+"（可选 local/s3）")
	}
	localStore, err := local.New(cfg.LocalRoot)
	if err != nil {
		return nil, dberr.Wrap(err, "初始化本地对象存储失败")
	}
	stores := map[string]risegostorage.Store{DriverLocal: localStore}
	p := &Provider{
		driver:          driver,
		stores:          stores,
		s3PublicBaseURL: strings.TrimRight(strings.TrimSpace(cfg.S3.PublicBaseURL), "/"),
		s3Prefix:        strings.Trim(strings.TrimSpace(cfg.S3.Prefix), "/"),
	}

	// 即使当前驱动为 local，只要配置了 bucket 也初始化 s3 实例，
	// 以便清理此前写入 S3 的附件对象；未配置 bucket 的本地模式不触碰 S3。
	if driver == DriverS3 || strings.TrimSpace(cfg.S3.Bucket) != "" {
		if strings.TrimSpace(cfg.S3.Bucket) == "" {
			return nil, errs.NewError("invalid_argument",
				"storage: driver=s3 时必须配置 storage.s3.bucket（config/storage.yaml 或 RISEGO_STORAGE_S3_BUCKET）")
		}
		s3Store, serr := s3driver.New(ctx, s3driver.Config{
			Bucket:        cfg.S3.Bucket,
			Region:        cfg.S3.Region,
			Endpoint:      cfg.S3.Endpoint,
			PathStyle:     cfg.S3.PathStyle,
			Prefix:        cfg.S3.Prefix,
			PublicBaseURL: cfg.S3.PublicBaseURL,
			URLExpiry:     cfg.S3.URLExpiry,
		})
		if serr != nil {
			return nil, dberr.Wrap(serr, "初始化 S3 对象存储失败")
		}
		stores[DriverS3] = s3Store
		if driver == DriverS3 {
			p.active = s3Store
		}
	}
	if p.active == nil {
		p.active = localStore
	}
	return p, nil
}

// Driver 返回当前生效的驱动名（写入新对象时记入 attachment.storage）。
func (p *Provider) Driver() string {
	if p == nil {
		return DriverLocal
	}
	return p.driver
}

// Store 按驱动名返回存储实例（用于按记录归属删除历史对象）。
func (p *Provider) Store(driver string) (risegostorage.Store, bool) {
	if p == nil {
		return nil, false
	}
	st, ok := p.stores[strings.ToLower(strings.TrimSpace(driver))]
	return st, ok
}

// WithContentType 设置对象 Content-Type（透传框架 Put 选项）。
func WithContentType(contentType string) risegostorage.PutOption {
	return risegostorage.WithContentType(contentType)
}

// WithMaxBytes 设置写入对象大小上限（透传框架 Put 选项，超限由驱动拒绝）。
func WithMaxBytes(n int64) risegostorage.PutOption {
	return risegostorage.WithMaxBytes(n)
}

// Put 写入对象（经当前生效驱动）。
func (p *Provider) Put(ctx context.Context, key string, r io.Reader, opts ...risegostorage.PutOption) error {
	return p.active.Put(ctx, key, r, opts...)
}

// Get 读取对象（经当前生效驱动）。
func (p *Provider) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	return p.active.Get(ctx, key)
}

// Delete 删除对象（经当前生效驱动）。
func (p *Provider) Delete(ctx context.Context, key string) error {
	return p.active.Delete(ctx, key)
}

// Exists 判断对象是否存在（经当前生效驱动）。
func (p *Provider) Exists(ctx context.Context, key string) (bool, error) {
	return p.active.Exists(ctx, key)
}

// URL 生成对象访问地址（经当前生效驱动；S3 驱动在配置 PublicBaseURL 时直接拼接，否则预签名）。
// 配置 prefix 时公开地址拼接为 PublicBaseURL/prefix/key，与对象实际键保持一致。
func (p *Provider) URL(ctx context.Context, key string, opts ...risegostorage.URLOption) (string, error) {
	if p != nil && p.driver == DriverS3 && p.s3PublicBaseURL != "" && len(opts) == 0 {
		if err := risegostorage.ValidateKey(key); err != nil {
			return "", err
		}
		if p.s3Prefix != "" {
			return p.s3PublicBaseURL + "/" + p.s3Prefix + "/" + key, nil
		}
		return p.s3PublicBaseURL + "/" + key, nil
	}
	return p.active.URL(ctx, key, opts...)
}
