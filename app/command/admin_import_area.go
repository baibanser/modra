package command

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/baibanser/risego/v2/database"
	"github.com/spf13/cobra"
)

// NewAdminImportAreaCommand 构造 admin:import-area 命令（CSV：id,pid,shortname,name,mergename,level,pinyin,code,zip,first,lng,lat）。
func NewAdminImportAreaCommand(db *database.DB) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:          "admin:import-area",
		Short:        "导入省市区地区数据（CSV，幂等）",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if db == nil {
				return fmt.Errorf("admin:import-area: 未配置数据库连接")
			}
			if strings.TrimSpace(file) == "" {
				return fmt.Errorf("admin:import-area: 请使用 --file 指定 CSV 文件")
			}
			f, err := os.Open(file)
			if err != nil {
				return err
			}
			defer f.Close()
			r := csv.NewReader(f)
			r.FieldsPerRecord = -1
			rows, err := r.ReadAll()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			inserted := int64(0)
			err = db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
				for i, row := range rows {
					if len(row) < 12 {
						continue
					}
					if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "id") {
						continue
					}
					id, e1 := strconv.ParseInt(strings.TrimSpace(row[0]), 10, 64)
					pid, e2 := strconv.ParseInt(strings.TrimSpace(row[1]), 10, 64)
					level, e3 := strconv.Atoi(strings.TrimSpace(row[5]))
					if e1 != nil || e2 != nil || e3 != nil || id <= 0 {
						continue
					}
					col := func(v string) any {
						if strings.TrimSpace(v) == "" {
							return nil
						}
						return strings.TrimSpace(v)
					}
					res, err := tx.Exec(ctx, `INSERT INTO "area" ("id","pid","shortname","name","mergename","level","pinyin","code","zip","first","lng","lat")
						VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`,
						id, pid, col(row[2]), col(row[3]), col(row[4]), level, col(row[6]), col(row[7]), col(row[8]), col(row[9]), col(row[10]), col(row[11]))
					if err != nil {
						return err
					}
					inserted += res.RowsAffected()
				}
				_, err := tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('area','id'), COALESCE((SELECT MAX("id") FROM "area"), 1), true)`)
				return err
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "地区导入完成：新增 %d 条\n", inserted)
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "CSV 文件路径（列：id,pid,shortname,name,mergename,level,pinyin,code,zip,first,lng,lat）")
	return cmd
}
