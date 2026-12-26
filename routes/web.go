// Package routes 负责 Web 页面与静态资源托管。
package routes

import (
	"errors"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

const (
	spaIndexPath = "public/admin/index.html"
)

// RegisterWeb 注册后台 SPA 静态资源、/uploads 与 /admin 回退。
//
// 静态目录由 bootstrap 在启动前确保存在（r.Static 对缺失目录会 panic）。
// /uploads：local 驱动继续由 r.Static 直接托管 storage/uploads（支持 Range/ETag）；
// s3 驱动改为按对象键从对象存储流式输出，保持同源 URL/CSP 不变。
// /admin 下的非静态、非 API 的 GET 请求返回 public/admin/index.html；
// /admin/api/* 永远不落入 SPA 回退，未匹配时返回 404。
func RegisterWeb(r *risego.Router, uploads *storage.Provider) {
	r.Static("/admin/assets", "public/admin/assets")
	r.Static("/admin/fa-assets", "public/admin/fa-assets")
	r.Static("/cms-assets", "public/cms-assets")
	if uploads != nil && uploads.Driver() == storage.DriverS3 {
		h := serveStoredUpload(uploads)
		r.Get("/uploads/{path...}", h)
		r.Head("/uploads/{path...}", h)
	} else {
		r.Static("/uploads", "storage/uploads")
	}

	r.Get("/admin", serveSPA)
	r.Get("/admin/{path...}", serveSPA)
}

// uploadMimeTypes 固定上传类型的响应 Content-Type（跨平台不依赖系统 mime.types）。
var uploadMimeTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".zip":  "application/zip",
	".rar":  "application/vnd.rar",
}

// serveStoredUpload 从对象存储读取并流式输出 /uploads/{key}（S3 驱动模式）。
// S3 未命中时回退读取本地 storage/uploads，兼容切换驱动前的历史 local 附件。
func serveStoredUpload(store *storage.Provider) risego.Handler {
	return func(c *risego.Context) error {
		key := strings.TrimPrefix(c.Param("path"), "/")
		if key == "" || strings.Contains(key, "\\") {
			return errs.ErrNotFound
		}
		ctx := c.Request().Context()
		rc, err := store.Get(ctx, key)
		if err != nil && storageErrCode(err) == "storage.not_found" {
			if localStore, ok := store.Store(storage.DriverLocal); ok {
				rc, err = localStore.Get(ctx, key)
			}
		}
		if err != nil {
			if code := storageErrCode(err); code == "storage.not_found" || code == "invalid_argument" {
				return errs.ErrNotFound
			}
			return err
		}
		defer func() { _ = rc.Close() }()
		ext := strings.ToLower(filepath.Ext(key))
		ct := uploadMimeTypes[ext]
		if ct == "" {
			ct = mime.TypeByExtension(ext)
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		c.Response().Header().Set("Cache-Control", "public, max-age=3600")
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")
		return c.Stream(ct, func(w io.Writer) error {
			_, cerr := io.Copy(w, rc)
			return cerr
		})
	}
}

// storageErrCode 读取 *errs.Error 业务码（非框架错误返回空串）。
func storageErrCode(err error) string {
	var ae *errs.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// serveSPA 读取构建产物 index.html 并写入响应（每次请求读取，重建前端后无需重启）。
func serveSPA(c *risego.Context) error {
	rel := strings.TrimPrefix(c.Param("path"), "/")
	if rel == "api" || strings.HasPrefix(rel, "api/") {
		return errs.ErrNotFound
	}
	body, err := os.ReadFile(spaIndexPath)
	if err != nil {
		if os.IsNotExist(err) {
			return errs.NewError("not_found", "后台前端尚未构建，请先在 web/ 目录执行 npm run build")
		}
		return errs.Wrap(err, "internal_error", "读取后台前端入口失败")
	}
	c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "no-cache")
	c.Response().SetBody(body)
	return nil
}
