package migrations

import (
	"strings"

	"github.com/baibanser/risego/v2/schema"
)

// sqlLiteral 将静态文案转成 SQL 单引号字面量（用于 COMMENT ON 语句）。
func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// commentTable 写入表注释（原生 schema.Table 未覆盖的 raw 建表语句使用）。
func commentTable(b *schema.Builder, table, text string) {
	b.Raw("COMMENT ON TABLE \"" + table + "\" IS " + sqlLiteral(text))
}

// commentColumns 批量写入列注释；每项为 [列名, 注释]。
func commentColumns(b *schema.Builder, table string, cols ...[2]string) {
	for _, c := range cols {
		b.Raw("COMMENT ON COLUMN \"" + table + "\".\"" + c[0] + "\" IS " + sqlLiteral(c[1]))
	}
}

// createIndex 创建普通索引（支持 DESC 等列表达式）。
func createIndex(b *schema.Builder, name, table, cols string) {
	b.Raw("CREATE INDEX IF NOT EXISTS \"" + name + "\" ON \"" + table + "\" (" + cols + ")")
}

// createLowerUniqueIndex 创建大小写不敏感的函数唯一索引（D-17）。
func createLowerUniqueIndex(b *schema.Builder, name, table, column string) {
	b.Raw("CREATE UNIQUE INDEX IF NOT EXISTS \"" + name + "\" ON \"" + table + "\" (lower(\"" + column + "\"))")
}
