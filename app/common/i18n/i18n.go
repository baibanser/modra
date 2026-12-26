// Package i18n 提供后台界面标题的 zh-cn 翻译（对齐 FastAdmin `__()`：未收录时原样返回）。
// 字典来源：FastAdmin 1.6.11 application/admin/lang/zh-cn.php 与 zh-cn/general/config.php，
// 另补充本项目新增的权限节点标题。数据库仍保存英文原始值，仅在服务端输出展示字段时翻译，
// 保证编辑表单回显与再次保存时的幂等性。
package i18n

import (
	"embed"
	"encoding/json"
	"log/slog"
)

//go:embed lang_zh_cn.json
var langFS embed.FS

var zhCN = load()

func load() map[string]string {
	raw, err := langFS.ReadFile("lang_zh_cn.json")
	if err != nil {
		slog.Error("加载 zh-cn 语言包失败", "err", err)
		return map[string]string{}
	}
	out := make(map[string]string)
	if err := json.Unmarshal(raw, &out); err != nil {
		slog.Error("解析 zh-cn 语言包失败", "err", err)
		return map[string]string{}
	}
	return out
}

// T 返回 key 的 zh-cn 翻译；未收录时原样返回。
func T(key string) string {
	if v, ok := zhCN[key]; ok {
		return v
	}
	return key
}

// Dict 返回语言包副本（供 /index/lang 下发）。
func Dict() map[string]string {
	out := make(map[string]string, len(zhCN))
	for k, v := range zhCN {
		out[k] = v
	}
	return out
}
