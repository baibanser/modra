package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	rconfig "github.com/baibanser/risego/v2/config"
	risegostorage "github.com/baibanser/risego/v2/storage"
)

func TestConfigDefaults(t *testing.T) {
	cfg := Config{}.WithDefaults()
	if cfg.Driver != DriverLocal || cfg.LocalRoot != "storage/uploads" || cfg.S3.URLExpiry != 15*time.Minute {
		t.Fatalf("默认存储配置异常: %+v", cfg)
	}
	cfg = Config{Driver: " S3 "}.WithDefaults()
	if cfg.Driver != DriverS3 {
		t.Fatalf("驱动名应归一化为小写 s3，实际 %q", cfg.Driver)
	}
}

func TestConfigLoadStorageYAMLAndEnv(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "config")
	cfg, err := rconfig.Load[Config]("storage", rconfig.WithDir(dir))
	if err != nil {
		t.Fatalf("加载 config/storage.yaml 失败: %v", err)
	}
	cfg = cfg.WithDefaults()
	if cfg.Driver != DriverLocal || cfg.S3.Bucket != "" || cfg.S3.URLExpiry != 15*time.Minute {
		t.Fatalf("config/storage.yaml 解析异常: %+v", cfg)
	}

	t.Setenv("RISEGO_STORAGE_DRIVER", "s3")
	t.Setenv("RISEGO_STORAGE_S3_BUCKET", "modra-uploads")
	t.Setenv("RISEGO_STORAGE_S3_ENDPOINT", "http://127.0.0.1:9000")
	t.Setenv("RISEGO_STORAGE_S3_PREFIX", "uploads")
	t.Setenv("RISEGO_STORAGE_S3_PATHSTYLE", "true")
	t.Setenv("RISEGO_STORAGE_S3_PUBLICBASEURL", "https://cdn.example.com")
	t.Setenv("RISEGO_STORAGE_S3_URLEXPIRY", "5m")
	cfg, err = rconfig.Load[Config]("storage", rconfig.WithDir(dir))
	if err != nil {
		t.Fatalf("加载全局存储配置失败: %v", err)
	}
	cfg = cfg.WithDefaults()
	s3 := cfg.S3
	if cfg.Driver != DriverS3 || s3.Bucket != "modra-uploads" || s3.Endpoint != "http://127.0.0.1:9000" ||
		s3.Prefix != "uploads" || !s3.PathStyle || s3.PublicBaseURL != "https://cdn.example.com" || s3.URLExpiry != 5*time.Minute {
		t.Fatalf("全局存储环境变量覆盖异常: %+v", cfg)
	}
}

func TestProviderLocal(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	p, err := New(ctx, Config{Driver: "local", LocalRoot: root})
	if err != nil {
		t.Fatalf("构造本地存储失败: %v", err)
	}
	if p.Driver() != DriverLocal {
		t.Fatalf("driver=%q，want local", p.Driver())
	}
	if _, ok := p.Store(DriverS3); ok {
		t.Fatal("未配置 bucket 的本地模式不应初始化 s3 实例")
	}
	if _, ok := p.Store(DriverLocal); !ok {
		t.Fatal("应始终提供 local 实例用于清理历史对象")
	}

	key := "20261222/abc123.txt"
	if exists, err := p.Exists(ctx, key); err != nil || exists {
		t.Fatalf("初始存在性应为 false: exists=%v err=%v", exists, err)
	}
	if err := p.Put(ctx, key, strings.NewReader("hello"), risegostorage.WithContentType("text/plain")); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if exists, err := p.Exists(ctx, key); err != nil || !exists {
		t.Fatalf("写入后存在性应为 true: exists=%v err=%v", exists, err)
	}
	rc, err := p.Get(ctx, key)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(body) != "hello" {
		t.Fatalf("读取内容=%q，want hello", string(body))
	}
	if err := p.Delete(ctx, key); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if exists, err := p.Exists(ctx, key); err != nil || exists {
		t.Fatalf("删除后存在性应为 false: exists=%v err=%v", exists, err)
	}
	if _, err := p.Get(ctx, key); err == nil {
		t.Fatal("删除后读取应返回错误")
	}
}

func TestProviderInvalidDriverAndMissingBucket(t *testing.T) {
	ctx := context.Background()
	if _, err := New(ctx, Config{Driver: "oss", LocalRoot: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "不支持的存储驱动") {
		t.Fatalf("非法驱动应报错: %v", err)
	}
	if _, err := New(ctx, Config{Driver: "s3", LocalRoot: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "storage.s3.bucket") {
		t.Fatalf("driver=s3 缺少 bucket 应报错: %v", err)
	}
}

// fakeS3 是路径风格（PathStyle）的最小 S3 兼容端点，用于验证驱动接入。
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	prefix  string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, f.prefix)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if f.objects == nil {
			f.objects = map[string][]byte{}
		}
		f.objects[key] = body
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		data, ok := f.objects[key]
		if !ok {
			s3NotFound(w)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case http.MethodHead:
		data, ok := f.objects[key]
		if !ok {
			s3NotFound(w)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func s3NotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`<Error><Code>NoSuchKey</Code><Message>object not found</Message></Error>`))
}

func TestProviderS3EndToEnd(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	fake := &fakeS3{prefix: "/uploads-bucket/"}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	ctx := context.Background()
	p, err := New(ctx, Config{
		Driver:    DriverS3,
		LocalRoot: t.TempDir(),
		S3: S3Config{
			Bucket:        "uploads-bucket",
			Region:        "us-east-1",
			Endpoint:      srv.URL,
			Prefix:        "media",
			PathStyle:     true,
			PublicBaseURL: "https://cdn.example.com",
		},
	})
	if err != nil {
		t.Fatalf("构造 S3 存储失败: %v", err)
	}
	if p.Driver() != DriverS3 {
		t.Fatalf("driver=%q，want s3", p.Driver())
	}
	if _, ok := p.Store(DriverS3); !ok {
		t.Fatal("应提供 s3 实例")
	}
	if _, ok := p.Store(DriverLocal); !ok {
		t.Fatal("s3 模式下仍应提供 local 实例用于清理历史对象")
	}

	key := "20261222/abc123.txt"
	if exists, err := p.Exists(ctx, key); err != nil || exists {
		t.Fatalf("初始存在性应为 false: exists=%v err=%v", exists, err)
	}
	if err := p.Put(ctx, key, bytes.NewReader([]byte("s3-hello")), risegostorage.WithContentType("text/plain")); err != nil {
		t.Fatalf("S3 写入失败: %v", err)
	}
	fake.mu.Lock()
	got, ok := fake.objects["media/"+key]
	fake.mu.Unlock()
	if !ok || string(got) != "s3-hello" {
		t.Fatalf("对象未按桶/前缀写入: ok=%v body=%q", ok, string(got))
	}
	if exists, err := p.Exists(ctx, key); err != nil || !exists {
		t.Fatalf("写入后存在性应为 true: exists=%v err=%v", exists, err)
	}
	rc, err := p.Get(ctx, key)
	if err != nil {
		t.Fatalf("S3 读取失败: %v", err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(body) != "s3-hello" {
		t.Fatalf("S3 读取内容=%q", string(body))
	}
	url, err := p.URL(ctx, key)
	if err != nil || url != "https://cdn.example.com/media/"+key {
		t.Fatalf("PublicBaseURL 下 URL 异常: %q err=%v", url, err)
	}
	if err := p.Delete(ctx, key); err != nil {
		t.Fatalf("S3 删除失败: %v", err)
	}
	if exists, err := p.Exists(ctx, key); err != nil || exists {
		t.Fatalf("删除后存在性应为 false: exists=%v err=%v", exists, err)
	}
}

func TestProviderS3PresignedURL(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	ctx := context.Background()
	p, err := New(ctx, Config{
		Driver:    DriverS3,
		LocalRoot: t.TempDir(),
		S3: S3Config{
			Bucket:    "uploads-bucket",
			Region:    "us-east-1",
			Endpoint:  "http://127.0.0.1:9000",
			Prefix:    "media",
			PathStyle: true,
		},
	})
	if err != nil {
		t.Fatalf("构造 S3 存储失败: %v", err)
	}
	url, err := p.URL(ctx, "20261222/a.png")
	if err != nil {
		t.Fatalf("生成预签名 URL 失败: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Signature=") || !strings.Contains(url, "/uploads-bucket/media/20261222/a.png") {
		t.Fatalf("预签名 URL 异常: %s", url)
	}
}
