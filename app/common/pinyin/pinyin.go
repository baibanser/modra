// Package pinyin 由中文标题生成拼音首字母（py）与全拼（pinyin），供后台菜单搜索使用。
package pinyin

import (
	"strings"
	"unicode"

	gp "github.com/mozillazg/go-pinyin"
)

// Convert 返回首字母串（如“系统配置”→“xtpz”）与全拼串（如“xitongpeizhi”）。
func Convert(text string) (py, full string) {
	args := gp.NewArgs()
	syllables := gp.LazyConvert(strings.TrimSpace(text), &args)
	var first, all strings.Builder
	for _, syllable := range syllables {
		syl := strings.ToLower(strings.TrimSpace(syllable))
		if syl == "" {
			continue
		}
		rs := []rune(syl)
		if len(rs) == 0 {
			continue
		}
		first.WriteRune(rs[0])
		all.WriteString(syl)
	}
	return sanitize(first.String()), sanitize(all.String())
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
