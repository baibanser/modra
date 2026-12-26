package service

import "github.com/baibanser/modra/app/admin/settings"

// LayoutOptions 是 init 接口下发给前端的布局默认值（前端可覆盖并持久化）。
type LayoutOptions struct {
	Skin        string `json:"skin"`
	MultipleNav bool   `json:"multiple_nav"`
	MultipleTab bool   `json:"multiple_tab"`
	ShowSubmenu bool   `json:"show_submenu"`
	Breadcrumb  bool   `json:"breadcrumb"`
}

// LayoutFromConfig 从后台配置转换布局选项。
func LayoutFromConfig(c settings.LayoutConfig) LayoutOptions {
	return LayoutOptions{
		Skin:        c.Skin,
		MultipleNav: c.MultipleNav,
		MultipleTab: c.MultipleTab,
		ShowSubmenu: c.ShowSubmenu,
		Breadcrumb:  c.Breadcrumb,
	}
}

// UploadOptions 是 init 接口下发给前端的上传配置（服务端仍执行最终校验）。
type UploadOptions struct {
	MaxSize   int64  `json:"maxsize"`
	Mimetype  string `json:"mimetype"`
	Chunking  bool   `json:"chunking"`
	ChunkSize int64  `json:"chunksize"`
}

// UploadFromConfig 从后台配置转换上传选项。
func UploadFromConfig(c settings.UploadConfig) UploadOptions {
	return UploadOptions{
		MaxSize:   c.MaxSize,
		Mimetype:  c.Mimetype,
		Chunking:  c.Chunking,
		ChunkSize: c.ChunkSize,
	}
}
