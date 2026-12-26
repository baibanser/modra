package routes

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2"
)

func TestServeStoredUpload(t *testing.T) {
	ctx := context.Background()
	p, err := storage.New(ctx, storage.Config{Driver: storage.DriverLocal, LocalRoot: t.TempDir()})
	if err != nil {
		t.Fatalf("构造存储失败: %v", err)
	}
	key := "20261222/abc123.png"
	if err := p.Put(ctx, key, bytes.NewReader([]byte("PNGDATA")), storage.WithContentType("image/png")); err != nil {
		t.Fatalf("写入对象失败: %v", err)
	}

	app := risego.New(
		risego.WithAddr(":0"),
		risego.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
	)
	app.Routes(func(r *risego.Router) {
		h := serveStoredUpload(p)
		r.Get("/uploads/{path...}", h)
		r.Head("/uploads/{path...}", h)
	})
	handler := app.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+key, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "PNGDATA" {
		t.Fatalf("读取上传对象响应异常: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type=%q，want image/png", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("Cache-Control=%q", cc)
	}

	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/uploads/"+key, nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD 上传对象响应异常: status=%d body=%q", head.Code, head.Body.String())
	}

	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/uploads/20261222/missing.png", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("不存在对象应返回 404，实际 %d", missing.Code)
	}

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/uploads/bad%20key.png", nil))
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("非法对象键应返回 404，实际 %d", invalid.Code)
	}
}

func TestServeStoredUploadS3FallsBackToLocal(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	ctx := context.Background()
	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<Error><Code>NoSuchKey</Code><Message>not found</Message></Error>`))
	}))
	defer s3Server.Close()

	root := t.TempDir()
	local, err := storage.New(ctx, storage.Config{Driver: storage.DriverLocal, LocalRoot: root})
	if err != nil {
		t.Fatalf("构造本地存储失败: %v", err)
	}
	key := "20261222/legacy.png"
	if err := local.Put(ctx, key, bytes.NewReader([]byte("LEGACY")), storage.WithContentType("image/png")); err != nil {
		t.Fatalf("写入本地历史文件失败: %v", err)
	}
	p, err := storage.New(ctx, storage.Config{
		Driver:    storage.DriverS3,
		LocalRoot: root,
		S3:        storage.S3Config{Bucket: "uploads-bucket", Region: "us-east-1", Endpoint: s3Server.URL, PathStyle: true},
	})
	if err != nil {
		t.Fatalf("构造 S3 存储失败: %v", err)
	}

	app := risego.New(risego.WithAddr(":0"), risego.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	app.Routes(func(r *risego.Router) {
		h := serveStoredUpload(p)
		r.Get("/uploads/{path...}", h)
		r.Head("/uploads/{path...}", h)
	})
	handler := app.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+key, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "LEGACY" {
		t.Fatalf("S3 未命中时应回退本地历史文件: status=%d body=%q", rec.Code, rec.Body.String())
	}

	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/uploads/20261222/missing.png", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("S3 与本地均未命中应返回 404，实际 %d", missing.Code)
	}
}
