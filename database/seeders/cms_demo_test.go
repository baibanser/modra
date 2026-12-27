package seeders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/cms"
)

func TestDemoDatasetIntegrity(t *testing.T) {
	data, err := loadDemoDataset()
	if err != nil {
		t.Fatalf("加载演示数据失败: %v", err)
	}
	got := map[string]int{
		"models": len(data.Models), "fields": len(data.Fields), "channels": len(data.Channels),
		"archives": len(data.Archives), "tags": len(data.Tags), "taggable": len(data.Taggable),
		"specials": len(data.Specials), "pages": len(data.Pages), "blocks": len(data.Blocks),
	}
	want := map[string]int{
		"models": 3, "fields": 9, "channels": 19, "archives": 94,
		"tags": 60, "taggable": 92, "specials": 1, "pages": 3, "blocks": 8,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s 数量 = %d，期望 %d", k, got[k], w)
		}
	}

	validTypes := map[string]bool{}
	for _, meta := range cms.FieldTypeList() {
		validTypes[meta.Type] = true
	}
	modelIDs := map[int64]bool{}
	modelTables := map[string]bool{}
	modelFields := map[int64]map[string]bool{}
	for _, m := range data.Models {
		if !cms.ValidModelTable(m.Table) {
			t.Errorf("模型表名非法: %q", m.Table)
		}
		if modelIDs[m.ID] || modelTables[m.Table] {
			t.Errorf("模型 ID/表名重复: %d %s", m.ID, m.Table)
		}
		modelIDs[m.ID] = true
		modelTables[m.Table] = true
		modelFields[m.ID] = map[string]bool{}
		if !json.Valid([]byte(m.Setting)) {
			t.Errorf("模型 %d setting 非法 JSON: %s", m.ID, m.Setting)
		}
		if m.CreateTime <= 0 || m.UpdateTime <= 0 {
			t.Errorf("模型 %d 时间戳非法", m.ID)
		}
	}
	fieldKeys := map[string]bool{}
	for _, f := range data.Fields {
		if f.Source != cms.SourceModel || !modelIDs[f.SourceID] {
			t.Errorf("字段 %d 来源或模型非法: %s/%d", f.ID, f.Source, f.SourceID)
		}
		if !cms.ValidFieldName(f.Name) {
			t.Errorf("字段名非法: %q", f.Name)
		}
		if !validTypes[f.Type] {
			t.Errorf("字段类型不支持: %s", f.Type)
		}
		if key := f.Source + ":" + f.Name; fieldKeys[key] {
			t.Errorf("字段名重复: %s", key)
		} else {
			fieldKeys[key] = true
		}
		for _, raw := range []string{f.Content, f.FilterList, f.Setting} {
			if !json.Valid([]byte(raw)) {
				t.Errorf("字段 %s 配置非法 JSON: %q", f.Name, raw)
			}
		}
		modelFields[f.SourceID][f.Name] = true
	}
	for _, m := range data.Models {
		if len(modelFields[m.ID]) == 0 {
			t.Errorf("模型 %d 缺少字段", m.ID)
		}
	}

	channelIDs := map[int64]bool{}
	channelSlugs := map[string]bool{}
	for _, c := range data.Channels {
		if channelIDs[c.ID] {
			t.Errorf("栏目 ID 重复: %d", c.ID)
		}
		channelIDs[c.ID] = true
		if c.Diyname != "" && channelSlugs[c.Diyname] {
			t.Errorf("栏目 diyname 重复: %s", c.Diyname)
		}
		channelSlugs[c.Diyname] = true
		if c.ModelID > 0 && !modelIDs[c.ModelID] {
			t.Errorf("栏目 %d 引用未知模型 %d", c.ID, c.ModelID)
		}
		if strings.Contains(c.Outlink, "__INDEX__") || strings.HasPrefix(c.Outlink, "javascript:") {
			t.Errorf("栏目 %d outlink 未转换: %q", c.ID, c.Outlink)
		}
		if c.Type == cms.ChannelTypeLink && c.Outlink == "" {
			t.Errorf("外链栏目 %d 缺少 outlink", c.ID)
		}
	}
	for _, c := range data.Channels {
		if c.ParentID > 0 && !channelIDs[c.ParentID] {
			t.Errorf("栏目 %d 引用未知父栏目 %d", c.ID, c.ParentID)
		}
	}

	archiveIDs := map[int64]bool{}
	for _, a := range data.Archives {
		if archiveIDs[a.ID] {
			t.Errorf("内容 ID 重复: %d", a.ID)
		}
		archiveIDs[a.ID] = true
		if !modelIDs[a.ModelID] {
			t.Errorf("内容 %d 引用未知模型 %d", a.ID, a.ModelID)
		}
		if !channelIDs[a.ChannelID] {
			t.Errorf("内容 %d 引用未知栏目 %d", a.ID, a.ChannelID)
		}
		if a.Content == "" {
			t.Errorf("内容 %d 缺少正文", a.ID)
		}
		expected := modelFields[a.ModelID]
		if len(a.Extra) != len(expected) {
			t.Errorf("内容 %d 自定义字段数量 = %d，期望 %d", a.ID, len(a.Extra), len(expected))
		}
		for k := range expected {
			if _, ok := a.Extra[k]; !ok {
				t.Errorf("内容 %d 缺少模型字段 %s", a.ID, k)
			}
		}
		for _, raw := range []string{a.Title, a.Image, a.Images, a.Content, a.Tags} {
			if strings.Contains(raw, "/assets/addons/") {
				t.Errorf("内容 %d 仍引用旧资源路径: %s", a.ID, raw)
			}
		}
	}

	tagIDs := map[int64]bool{}
	tagNames := map[string]bool{}
	for _, tg := range data.Tags {
		if tagIDs[tg.ID] || tagNames[tg.Name] {
			t.Errorf("标签重复: %d %s", tg.ID, tg.Name)
		}
		tagIDs[tg.ID] = true
		tagNames[tg.Name] = true
	}
	pairs := map[[2]int64]bool{}
	for _, tg := range data.Taggable {
		if !tagIDs[tg.TagID] || !archiveIDs[tg.ArchivesID] {
			t.Errorf("标签关联 %d 引用不存在: tag=%d archives=%d", tg.ID, tg.TagID, tg.ArchivesID)
		}
		key := [2]int64{tg.TagID, tg.ArchivesID}
		if pairs[key] {
			t.Errorf("标签关联重复: %v", key)
		}
		pairs[key] = true
	}

	specialSlugs := map[string]bool{}
	for _, s := range data.Specials {
		if s.Diyname != "" && specialSlugs[s.Diyname] {
			t.Errorf("专题 diyname 重复: %s", s.Diyname)
		}
		specialSlugs[s.Diyname] = true
		for _, id := range strings.Split(s.TagIDs, ",") {
			if id == "" {
				continue
			}
			tid, err := strconv.ParseInt(id, 10, 64)
			if err != nil || !tagIDs[tid] {
				t.Errorf("专题 %d 标签 ID 非法: %q", s.ID, id)
			}
		}
	}
	pageSlugs := map[string]bool{}
	for _, p := range data.Pages {
		if p.Diyname == "" || pageSlugs[p.Diyname] {
			t.Errorf("单页 diyname 为空或重复: %q", p.Diyname)
		}
		pageSlugs[p.Diyname] = true
	}
	blockNames := map[string]bool{}
	frontBlockTypes := map[string]bool{
		"home_banner": true, "home_notice": true, "home_bottom": true,
		"channel_sidebar": true, "channel_bottom": true, "archive_bottom": true,
		"page_bottom": true, "special_banner": true,
	}
	assetRoot := filepath.Join("..", "..", "public", "cms-assets")
	for _, b := range data.Blocks {
		if b.Name == "" || blockNames[b.Name] {
			t.Errorf("区块名称为空或重复: %q", b.Name)
		}
		blockNames[b.Name] = true
		if !frontBlockTypes[b.Type] {
			t.Errorf("区块 %d type 未映射到前台区块位: %q", b.ID, b.Type)
		}
		if b.URL != "" && !strings.HasPrefix(b.URL, "/") && !strings.HasPrefix(b.URL, "https://") && !strings.HasPrefix(b.URL, "http://") {
			t.Errorf("区块 %d URL 非法: %q", b.ID, b.URL)
		}
	}
	checkAssets := func(owner, raw string) {
		for _, p := range strings.Split(raw, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if !strings.Contains(p, "/cms-assets/") {
				continue
			}
			idx := strings.Index(p, "/cms-assets/")
			rel := strings.TrimPrefix(p[idx:], "/cms-assets/")
			if _, err := os.Stat(filepath.Join(assetRoot, rel)); err != nil {
				t.Errorf("%s 引用资源不存在: %s", owner, p)
			}
		}
	}
	for _, b := range data.Blocks {
		checkAssets("区块", b.Image)
	}
	for _, a := range data.Archives {
		checkAssets("内容图片", a.Image)
		checkAssets("内容多图", a.Images)
		for _, v := range a.Extra {
			checkAssets("模型字段", v)
		}
	}
	for _, s := range data.Specials {
		checkAssets("专题", s.Image)
		checkAssets("专题", s.Banner)
	}
}
