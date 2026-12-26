package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCMSConfigPrune 清理已裁剪的 CMS 站点配置项（审核/投稿/评论/伪静态/主题等），
// 仅保留与当前项目定位一致的基础信息与栏目授权配置。
type MigrationCMSConfigPrune struct{}

func (MigrationCMSConfigPrune) Name() string { return "0015_cms_config_prune" }

func (MigrationCMSConfigPrune) Up(b *schema.Builder) error {
	b.Raw(`DELETE FROM "cms_config" WHERE "key" NOT IN ('sitename','sitelogo','title','keywords','description','channelallocate')`)
	return nil
}

func (MigrationCMSConfigPrune) Down(b *schema.Builder) error {
	// 被删除的配置项属于已裁剪功能，不回填旧值。
	return nil
}
