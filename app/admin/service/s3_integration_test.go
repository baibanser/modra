//go:build integration

package service_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/storage"
)

// fakeS3Uploads 路径风格 S3 兼容端点（测试上传/删除）。
type fakeS3Uploads struct {
	mu      sync.Mutex
	objects map[string][]byte
	prefix  string
}

func (f *fakeS3Uploads) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, f.prefix)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		if f.objects == nil {
			f.objects = map[string][]byte{}
		}
		f.objects[key] = body
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		data, ok := f.objects[key]
		if !ok {
			uploadS3NotFound(w)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case http.MethodHead:
		data, ok := f.objects[key]
		if !ok {
			uploadS3NotFound(w)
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

func (f *fakeS3Uploads) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objects[key]
	return ok
}

func uploadS3NotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`<Error><Code>NoSuchKey</Code><Message>object not found</Message></Error>`))
}

func TestUploadWithS3Storage(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	ctx := context.Background()
	fake := &fakeS3Uploads{prefix: "/uploads-bucket/"}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	provider, err := storage.New(ctx, storage.Config{
		Driver:    storage.DriverS3,
		LocalRoot: t.TempDir(),
		S3: storage.S3Config{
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

	db, _ := newAuthEnv(t, 10)
	cfgSvc := service.NewConfigService(db, nil, nil)
	uploadCfg := settings.UploadConfig{MaxSize: 1 << 20, Mimetype: "png,jpg,txt", Chunking: true, ChunkSize: 1024}
	up := service.NewUploadService(db, uploadCfg, cfgSvc).WithStorage(provider)
	attSvc := service.NewAttachmentService(db).WithStorage(provider)

	imgData := makePNG(t)
	res, err := up.Upload(ctx, imgData, "云存储.png", "", "category1", 1, 0)
	if err != nil {
		t.Fatalf("S3 上传失败: %v", err)
	}
	if !strings.HasPrefix(res.URL, "/uploads/") || !strings.HasSuffix(res.URL, ".png") {
		t.Fatalf("返回 url 异常: %+v", res)
	}
	key := strings.TrimPrefix(res.URL, "/uploads/")
	if !fake.has("media/" + key) {
		t.Fatalf("对象未写入 S3 桶（prefix=media）: key=%s", key)
	}
	wantFull := "https://cdn.example.com/media/" + key
	if res.FullURL != wantFull {
		t.Fatalf("FullURL=%q，want %q", res.FullURL, wantFull)
	}

	var storageName, url string
	rows, err := db.Query(ctx, `SELECT "storage", "url" FROM "attachment" WHERE "id"=$1`, res.ID)
	if err != nil {
		t.Fatalf("查询附件记录失败: %v", err)
	}
	if rows.Next() {
		if err := rows.Scan(&storageName, &url); err != nil {
			rows.Close()
			t.Fatalf("读取附件记录失败: %v", err)
		}
	}
	rows.Close()
	if storageName != storage.DriverS3 || url != res.URL {
		t.Fatalf("附件记录异常: storage=%q url=%q", storageName, url)
	}

	// 同内容重复上传复用同一对象键，不重复写入（仅新增记录）
	res2, err := up.Upload(ctx, imgData, "again.png", "", "", 1, 0)
	if err != nil || res2.URL != res.URL {
		t.Fatalf("同内容上传应复用同一对象键: %+v err=%v", res2, err)
	}
	if _, err := attSvc.Del(ctx, []int64{res.ID}); err != nil {
		t.Fatalf("删除附件失败: %v", err)
	}
	if !fake.has("media/" + key) {
		t.Fatal("仍有附件引用时不应删除 S3 对象")
	}
	if _, err := attSvc.Del(ctx, []int64{res2.ID}); err != nil {
		t.Fatalf("删除附件失败: %v", err)
	}
	if fake.has("media/" + key) {
		t.Fatal("无引用后应删除 S3 对象")
	}
}
