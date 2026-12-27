//go:build integration

package service_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/password"
)

func makePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1, 1, color.RGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func TestP3UploadConfigCategoryProfile(t *testing.T) {
	ctx := context.Background()
	db, auth := newAuthEnv(t, 10)
	pw := password.Test([]byte("auth-test-secret-0123456789abcdef"))
	cfgSvc := service.NewConfigService(db, nil, nil)

	// ---------- 上传 / 附件 ----------
	dir := t.TempDir()
	uploadDir := filepath.Join(dir, "uploads")
	chunkDir := filepath.Join(dir, "chunks")
	uploadCfg := settings.UploadConfig{MaxSize: 1 << 20, Mimetype: "png,jpg,txt", Chunking: true, ChunkSize: 1024}
	up := service.NewUploadService(db, uploadCfg, cfgSvc).WithDirs(uploadDir, chunkDir)
	attSvc := service.NewAttachmentService(db).WithUploadDir(uploadDir)
	imgData := makePNG(t)
	res1, err := up.Upload(ctx, imgData, "测试图.png", "ep", "category1", 1, 0)
	if err != nil {
		t.Fatalf("上传图片失败: %v", err)
	}
	if res1.ID <= 0 || !strings.HasPrefix(res1.URL, "/uploads/") || !strings.HasSuffix(res1.URL, ".png") || res1.FullURL != res1.URL {
		t.Fatalf("上传结果异常: %+v", res1)
	}
	rel := strings.TrimPrefix(res1.URL, "/uploads/")
	if _, err := os.Stat(filepath.Join(uploadDir, rel)); err != nil {
		t.Fatalf("上传文件未落盘: %v", err)
	}
	// 非法扩展名 / 超限 / 伪图片
	if _, err := up.Upload(ctx, []byte("x"), "evil.php", "", "", 1, 0); err == nil || !strings.Contains(err.Error(), "不支持的文件类型") {
		t.Fatalf("非法扩展名应被拒绝: %v", err)
	}
	big := make([]byte, (1<<20)+1)
	if _, err := up.Upload(ctx, big, "big.txt", "", "", 1, 0); err == nil || !strings.Contains(err.Error(), "超出限制") {
		t.Fatalf("超大文件应被拒绝: %v", err)
	}
	if _, err := up.Upload(ctx, []byte("not an image"), "fake.png", "", "", 1, 0); err == nil || !strings.Contains(err.Error(), "图片文件格式不正确") {
		t.Fatalf("伪图片应被拒绝: %v", err)
	}
	// 同内容去重：同一 URL，多条记录；删一条保留文件，删第二条删除文件
	res2, err := up.Upload(ctx, imgData, "again.png", "", "", 1, 0)
	if err != nil || res2.URL != res1.URL {
		t.Fatalf("同内容上传应复用同一 URL: %+v err=%v", res2, err)
	}
	if _, err := attSvc.Del(ctx, []int64{res1.ID}); err != nil {
		t.Fatalf("删除附件失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, rel)); err != nil {
		t.Fatalf("仍有记录引用时不应删除物理文件: %v", err)
	}
	// 分片上传：2 片 → merge
	split := len(imgData) / 2
	if _, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunktest1234", ChunkIndex: 0, ChunkCount: 2, Filename: "chunk.png", Data: imgData[:split], AdminID: 1}); err != nil {
		t.Fatalf("上传分片 0 失败: %v", err)
	}
	if _, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunktest1234", ChunkIndex: 1, ChunkCount: 2, Filename: "chunk.png", Data: imgData[split:], AdminID: 1}); err != nil {
		t.Fatalf("上传分片 1 失败: %v", err)
	}
	merged, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunktest1234", ChunkCount: 2, Filename: "chunk.png", Action: "merge", AdminID: 1})
	if err != nil || merged.URL != res1.URL {
		t.Fatalf("分片合并结果异常: %+v err=%v", merged, err)
	}
	if _, err := os.Stat(filepath.Join(chunkDir, "1", "chunktest1234")); !os.IsNotExist(err) {
		t.Fatalf("合并后分片目录应被清理")
	}
	// 同一分片目录累计大小不得超过单文件上限
	bigPart := bytes.Repeat([]byte("a"), 600<<10)
	if _, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunkcap1234", ChunkIndex: 0, ChunkCount: 2, Filename: "big.txt", Data: bigPart, AdminID: 1}); err != nil {
		t.Fatalf("上传首片失败: %v", err)
	}
	if _, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunkcap1234", ChunkIndex: 1, ChunkCount: 2, Filename: "big.txt", Data: bigPart, AdminID: 1}); err == nil || !strings.Contains(err.Error(), "超出限制") {
		t.Fatalf("分片累计大小超限应被拒绝: %v", err)
	}
	if _, err := up.UploadChunk(ctx, service.ChunkInput{ChunkID: "chunkcap1234", Action: "clean", AdminID: 1}); err != nil {
		t.Fatalf("清理分片目录失败: %v", err)
	}
	// 超过 24 小时的过期分片目录在下次上传时被清理
	staleDir := filepath.Join(chunkDir, "1", "stale12345678")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatalf("创建过期分片目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "chunk_0.part"), []byte("x"), 0o644); err != nil {
		t.Fatalf("写入过期分片失败: %v", err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(staleDir, oldTime, oldTime); err != nil {
		t.Fatalf("修改目录时间失败: %v", err)
	}
	freshUpload := service.NewUploadService(db, uploadCfg, cfgSvc).WithDirs(uploadDir, chunkDir)
	if _, err := freshUpload.UploadChunk(ctx, service.ChunkInput{ChunkID: "fresh12345678", ChunkIndex: 0, ChunkCount: 1, Filename: "x.txt", Data: []byte("x"), AdminID: 1}); err != nil {
		t.Fatalf("上传新分片失败: %v", err)
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("过期分片目录应被清理: %v", err)
	}
	if _, err := attSvc.Del(ctx, []int64{res2.ID, merged.ID}); err != nil {
		t.Fatalf("删除附件失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, rel)); !os.IsNotExist(err) {
		t.Fatalf("无引用后物理文件应被删除")
	}

	// ---------- 配置中心 ----------
	idx, err := cfgSvc.Index(ctx)
	if err != nil || len(idx.TypeList) != 23 || len(idx.GroupList) < 3 {
		t.Fatalf("配置索引异常: types=%d groups=%d err=%v", len(idx.TypeList), len(idx.GroupList), err)
	}
	// 配置中心输出应已完成 zh-cn 翻译（分组标题与配置项标题）
	foundTranslatedGroup, foundSiteName := false, false
	for _, g := range idx.GroupList {
		if g.Name == "basic" && g.Title == "基础配置" {
			foundTranslatedGroup = true
		}
		for _, item := range g.List {
			if item.Name == "name" && item.Title == "站点名称" {
				foundSiteName = true
			}
		}
	}
	if !foundTranslatedGroup || !foundSiteName {
		t.Fatalf("配置中心标题未按 zh-cn 翻译: group=%v siteName=%v", foundTranslatedGroup, foundSiteName)
	}
	if err := cfgSvc.SaveValues(ctx, map[string]string{"name": "集成测试站点", "cdnurl": "https://evil.example.com"}); err != nil {
		t.Fatalf("保存配置失败: %v", err)
	}
	site, _ := cfgSvc.All(ctx)
	if site["name"] != "集成测试站点" {
		t.Fatalf("站点名未保存: %q", site["name"])
	}
	if site["cdnurl"] == "https://evil.example.com" {
		t.Fatal("cdnurl 不允许在线修改")
	}
	// 配置保存校验：未知变量、必填为空、array 非 JSON 均应拒绝
	if err := cfgSvc.SaveValues(ctx, map[string]string{"not_exists_cfg": "x"}); err == nil || !strings.Contains(err.Error(), "配置项不存在") {
		t.Fatalf("未知配置项应被拒绝: %v", err)
	}
	if err := cfgSvc.SaveValues(ctx, map[string]string{"name": "  "}); err == nil || !strings.Contains(err.Error(), "站点名称") {
		t.Fatalf("必填配置为空应被拒绝并提示中文标题: %v", err)
	}
	if err := cfgSvc.SaveValues(ctx, map[string]string{"configgroup": "{bad json"}); err == nil || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("array 配置非法 JSON 应被拒绝: %v", err)
	}
	// 公开站点配置白名单：保存 SMTP 密码后仍不得外泄
	if err := cfgSvc.SaveValues(ctx, map[string]string{"mail_smtp_pass": "smtp-secret-123", "mail_smtp_user": "smtp-user"}); err != nil {
		t.Fatalf("保存 SMTP 配置失败: %v", err)
	}
	pub, err := cfgSvc.PublicSite(ctx)
	if err != nil {
		t.Fatalf("读取公开配置失败: %v", err)
	}
	for _, forbidden := range []string{"mail_smtp_pass", "mail_smtp_user", "forbiddenip", "configgroup"} {
		if _, ok := pub[forbidden]; ok {
			t.Fatalf("PublicSite 泄露敏感配置 %q", forbidden)
		}
	}
	if pub["name"] != "集成测试站点" || pub["fixedpage"] != "dashboard" {
		t.Fatalf("PublicSite 白名单字段异常: %#v", pub)
	}
	if !strings.Contains(pub["categorytype"], "单页") {
		t.Fatalf("PublicSite 字典标签应翻译为中文: %s", pub["categorytype"])
	}
	cfgID, err := cfgSvc.AddConfig(ctx, service.ConfigSaveInput{Name: "select_cat", GroupKey: "basic", Title: "分类选择", Type: "selectpage", Setting: `{"table":"category","primarykey":"id","field":"name"}`})
	if err != nil {
		t.Fatalf("新增配置失败: %v", err)
	}
	if _, err := cfgSvc.AddConfig(ctx, service.ConfigSaveInput{Name: "select_cat", GroupKey: "basic", Title: "重复", Type: "string"}); err == nil {
		t.Fatal("重复变量名应被拒绝")
	}
	spRes, err := cfgSvc.ConfigSelectPage(ctx, cfgID, "", 1, 10)
	if err != nil || spRes.Total < 13 || len(spRes.Rows) == 0 {
		t.Fatalf("配置 selectpage 异常: %+v err=%v", spRes, err)
	}
	badID, _ := cfgSvc.AddConfig(ctx, service.ConfigSaveInput{Name: "bad_table", GroupKey: "basic", Title: "非法表", Type: "selectpage", Setting: `{"table":"pg_user","primarykey":"oid","field":"usename"}`})
	if _, err := cfgSvc.ConfigSelectPage(ctx, badID, "", 1, 10); err == nil {
		t.Fatal("白名单外表名应被拒绝")
	}
	if _, err := cfgSvc.DelConfig(ctx, []int64{cfgID, badID}); err != nil {
		t.Fatalf("删除配置失败: %v", err)
	}
	if fields, err := cfgSvc.FieldsList(ctx, "category"); err != nil || len(fields) == 0 {
		t.Fatalf("字段清单异常: %v", err)
	}
	if _, err := cfgSvc.FieldsList(ctx, "admin"); err == nil {
		t.Fatal("敏感表 admin 不应允许查询字段清单")
	}
	if _, err := cfgSvc.FieldsList(ctx, "pg_user"); err == nil {
		t.Fatal("白名单外表的字段清单应被拒绝")
	}

	// ---------- 分类 ----------
	catSvc := service.NewCategoryService(db, cfgSvc)
	parentID, err := catSvc.Add(ctx, service.CategorySaveInput{PID: 0, Type: "page", Name: "测试父类", Flag: "hot,recommend", Status: "normal"})
	if err != nil {
		t.Fatalf("新增分类失败: %v", err)
	}
	childID, err := catSvc.Add(ctx, service.CategorySaveInput{PID: parentID, Type: "page", Name: "测试子类", Status: "normal"})
	if err != nil {
		t.Fatalf("新增子分类失败: %v", err)
	}
	if err := catSvc.EditSave(ctx, parentID, service.CategorySaveInput{PID: childID, Type: "page", Name: "测试父类", Status: "normal"}); err == nil {
		t.Fatal("父级环应被拒绝")
	}
	if _, err := catSvc.Del(ctx, []int64{parentID}); err == nil || !strings.Contains(err.Error(), "存在子分类") {
		t.Fatalf("含子分类应拒绝删除: %v", err)
	}
	total, roots, err := catSvc.Tree(ctx, "page", "")
	if err != nil || total < 13 || len(roots) == 0 {
		t.Fatalf("分类树异常: total=%d roots=%d err=%v", total, len(roots), err)
	}
	if _, err := catSvc.Multi(ctx, []int64{childID}, "hidden"); err != nil {
		t.Fatalf("分类 multi 失败: %v", err)
	}
	if n, err := catSvc.SelectPage(ctx, "page", nil, "测试", 1, 10); err != nil || n.Total < 2 {
		t.Fatalf("分类 selectpage 异常: %+v err=%v", n, err)
	}
	_, _ = catSvc.Del(ctx, []int64{childID})
	_, _ = catSvc.Del(ctx, []int64{parentID})

	// ---------- 个人资料 ----------
	profSvc := service.NewProfileService(db, pw)
	// 先登录建立带 loginip 的有效会话
	sess := newSession(t)
	if _, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "Admin@123456", IP: "127.0.0.1", Session: sess}); err != nil {
		t.Fatalf("管理员登录失败: %v", err)
	}
	// 改密必须校验当前密码
	if _, err := profSvc.Update(ctx, 1, service.ProfileInput{Nickname: "Admin2", Email: "admin@example.com", Mobile: "", Avatar: "/assets/img/avatar.png", Password: "NewPass@123"}); err == nil {
		t.Fatal("缺少当前密码时改密应被拒绝")
	}
	changed, err := profSvc.Update(ctx, 1, service.ProfileInput{Nickname: "Admin2", Email: "admin@example.com", Mobile: "", Avatar: "/assets/img/avatar.png", Password: "NewPass@123", OldPassword: "Admin@123456"})
	if err != nil || !changed {
		t.Fatalf("更新个人资料失败: changed=%v err=%v", changed, err)
	}
	if err := auth.RefreshSession(ctx, sess, 1); err != nil {
		t.Fatalf("改密后刷新会话失败: %v", err)
	}
	if _, ok := auth.VerifySession(ctx, 1, sess.GetString(service.SessionToken), sess.GetString(service.SessionSafe), "127.0.0.1"); !ok {
		t.Fatal("改密后当前会话应保持有效")
	}
	if _, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "NewPass@123", IP: "127.0.0.1", Session: newSession(t)}); err != nil {
		t.Fatalf("新密码登录失败: %v", err)
	}
	p, groups, err := profSvc.Get(ctx, 1)
	if err != nil || p.Nickname != "Admin2" || len(groups) == 0 {
		t.Fatalf("读取个人资料异常: %+v groups=%v err=%v", p, groups, err)
	}
}
