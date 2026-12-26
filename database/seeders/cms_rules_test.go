package seeders

import (
	"testing"

	domain "github.com/baibanser/modra/app/common/cms"
)

// TestCmsRuleSeedsNoCollisionAndValidParents 防止 CMS 规则种子与既有规则 ID 冲突或父节点缺失。
func TestCmsRuleSeedsNoCollisionAndValidParents(t *testing.T) {
	existing := map[int64]string{}
	maxID := int64(0)
	for _, r := range RuleSeeds {
		existing[r.ID] = r.Name
		if r.ID > maxID {
			maxID = r.ID
		}
	}
	seenIDs := map[int64]bool{}
	seenNames := map[string]bool{}
	for _, r := range CmsRuleSeeds {
		if existing[r.ID] != "" {
			t.Errorf("CMS 规则 ID %d 与既有规则 %q 冲突", r.ID, existing[r.ID])
		}
		if r.ID <= maxID {
			t.Errorf("CMS 规则 ID %d 应大于既有最大 ID %d", r.ID, maxID)
		}
		if seenIDs[r.ID] {
			t.Errorf("CMS 规则 ID %d 重复", r.ID)
		}
		if seenNames[r.Name] {
			t.Errorf("CMS 规则 name %q 重复", r.Name)
		}
		seenIDs[r.ID] = true
		seenNames[r.Name] = true
	}
	for _, r := range CmsRuleSeeds {
		if r.PID != 0 && !seenIDs[r.PID] {
			t.Errorf("CMS 规则 %q 的父节点 %d 不存在", r.Name, r.PID)
		}
	}
}

// TestCmsConfigDefsUnique 校验 CMS 配置项默认值可序列化为合法 JSON 且名称唯一。
func TestCmsConfigDefsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range domain.ConfigDefs {
		if seen[d.Name] {
			t.Errorf("配置项 %q 重复", d.Name)
		}
		seen[d.Name] = true
		if d.GroupKey == "" || d.Title == "" {
			t.Errorf("配置项 %q 缺少分组或标题", d.Name)
		}
		if _, err := domain.ConfigDefaultJSONB(d); err != nil {
			t.Errorf("配置项 %q 默认值无法序列化: %v", d.Name, err)
		}
	}
}
