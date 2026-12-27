package controller

import (
	"io"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// UploadController 提供 POST /admin/api/ajax/upload（普通 + 分片上传）。
type UploadController struct {
	uploads *service.UploadService
}

// NewUploadController 构造上传控制器。
func NewUploadController(uploads *service.UploadService) *UploadController {
	return &UploadController{uploads: uploads}
}

// Upload POST /admin/api/ajax/upload。
func (ctl *UploadController) Upload(c *risego.Context) error {
	identity := service.IdentityFrom(c)
	if identity == nil || identity.Admin == nil {
		return response.Fail(c, "请先登录")
	}
	r := c.Request()
	// 内存阈值低于全局 BodyLimit（upload.maxsize+1MB），避免大文件在内存中多份拷贝；超出部分落临时文件。
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		return response.Fail(c, "上传数据解析失败")
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	ctx := r.Context()
	maxSize := ctl.uploads.MaxSize()
	chunkID := strings.TrimSpace(r.FormValue("chunkid"))
	action := strings.ToLower(strings.TrimSpace(r.FormValue("action")))
	if chunkID != "" || r.FormValue("chunkindex") != "" {
		var data []byte
		if action != "clean" {
			f, _, err := r.FormFile("file")
			if err != nil {
				return response.Fail(c, "请选择要上传的分片")
			}
			defer f.Close()
			data, err = io.ReadAll(io.LimitReader(f, maxSize+1))
			if err != nil {
				return response.Fail(c, "读取分片失败")
			}
			if int64(len(data)) > maxSize {
				return response.Fail(c, "文件大小超出限制")
			}
		}
		idx, _ := strconv.Atoi(r.FormValue("chunkindex"))
		count, _ := strconv.Atoi(r.FormValue("chunkcount"))
		service.SetOperationTitle(c, "上传附件")
		res, err := ctl.uploads.UploadChunk(ctx, service.ChunkInput{
			ChunkID: chunkID, ChunkIndex: idx, ChunkCount: count, Filename: r.FormValue("filename"), Action: action,
			Data: data, ExtParam: r.FormValue("extparam"), Category: r.FormValue("category"), AdminID: identity.Admin.ID,
		})
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "上传成功", res)
	}

	f, hdr, err := r.FormFile("file")
	if err != nil {
		return response.Fail(c, "请选择要上传的文件")
	}
	defer f.Close()
	if hdr.Size > maxSize {
		return response.Fail(c, "文件大小超出限制")
	}
	service.SetOperationTitle(c, "上传附件")
	res, err := ctl.uploads.UploadStream(ctx, f, hdr.Size, hdr.Filename, r.FormValue("extparam"), r.FormValue("category"), identity.Admin.ID, 0)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "上传成功", res)
}
