package command

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/risego/v2/database"
	"github.com/spf13/cobra"
)

func randomPlain(n int) (string, error) {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", err
		}
		out[i] = chars[v.Int64()]
	}
	return string(out), nil
}

// NewAdminResetPasswordCommand 构造 admin:reset-password：重置管理员密码（Argon2id）并清空 token/失败次数。
func NewAdminResetPasswordCommand(db *database.DB) *cobra.Command {
	var username, plain string
	cmd := &cobra.Command{
		Use:          "admin:reset-password",
		Short:        "重置后台管理员密码（运维救急）",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if db == nil {
				return fmt.Errorf("admin:reset-password: 未配置数据库连接（请设置 RISEGO_DATABASE_DSN）")
			}
			username = strings.TrimSpace(username)
			if username == "" {
				username = "admin"
			}
			plain = strings.TrimSpace(plain)
			if plain == "" {
				plain = os.Getenv("ADMIN_RESET_PASSWORD")
			}
			generated := false
			if plain == "" {
				p, err := randomPlain(16)
				if err != nil {
					return err
				}
				plain = p
				generated = true
			}
			if n := len(plain); n < 6 || n > 30 {
				return fmt.Errorf("密码长度必须在6-30位")
			}
			hasher := password.Default(nil)
			hash, err := hasher.Hash(plain)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			now := time.Now().UTC()
			rows, err := db.Query(ctx, `UPDATE "admin" SET "password"=$1,"token"='',"loginfailure"=0,"updatetime"=$2
				WHERE lower("username")=lower($3) RETURNING "id"`, hash, now, username)
			if err != nil {
				return err
			}
			var id int64
			if rows.Next() {
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if id == 0 {
				return fmt.Errorf("管理员 %q 不存在", username)
			}
			content, _ := json.Marshal(map[string]any{"result": "成功", "msg": "命令行重置密码", "params": map[string]any{"username": username}})
			_, _ = db.Exec(ctx, `INSERT INTO "admin_log" ("admin_id","username","url","title","content","ip","useragent","createtime")
				VALUES ($1,$2,'/cli/admin:reset-password','重置密码',$3,'127.0.0.1','cli',$4)`, id, username, string(content), now)
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "已重置管理员 %s 的密码，并清空登录令牌与失败次数。\n", username)
			if generated {
				fmt.Fprintf(out, "新密码（仅本次显示）：%s\n", plain)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&username, "username", "admin", "管理员用户名")
	cmd.Flags().StringVar(&plain, "password", "", "新密码（留空则读取 ADMIN_RESET_PASSWORD 或随机生成）")
	return cmd
}

// NewAdminCleanTempCommand 构造 admin:clean-temp：清理过期分片临时目录与上传遗留 .tmp 文件。
func NewAdminCleanTempCommand() *cobra.Command {
	var days int
	var root string
	cmd := &cobra.Command{
		Use:          "admin:clean-temp",
		Short:        "清理过期分片目录与遗留的 .tmp 上传文件",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days <= 0 {
				days = 1
			}
			cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
			chunkDir := filepath.Join(root, "chunks")
			uploadDir := filepath.Join(root, "uploads")
			removedDirs, removedFiles := 0, 0
			if entries, err := os.ReadDir(chunkDir); err == nil {
				// 分片目录结构：storage/chunks/<admin_id>/<chunk_id>；同时兼容历史扁平目录。
				for _, adminEntry := range entries {
					if !adminEntry.IsDir() {
						continue
					}
					adminPath := filepath.Join(chunkDir, adminEntry.Name())
					children, cerr := os.ReadDir(adminPath)
					if cerr != nil {
						continue
					}
					hasSubDir := false
					for _, child := range children {
						if !child.IsDir() {
							continue
						}
						hasSubDir = true
						info, ierr := child.Info()
						if ierr != nil {
							continue
						}
						if info.ModTime().Before(cutoff) {
							if os.RemoveAll(filepath.Join(adminPath, child.Name())) == nil {
								removedDirs++
							}
						}
					}
					if !hasSubDir {
						if info, ierr := adminEntry.Info(); ierr == nil && info.ModTime().Before(cutoff) {
							if os.RemoveAll(adminPath) == nil {
								removedDirs++
							}
						}
						continue
					}
					if rest, rerr := os.ReadDir(adminPath); rerr == nil && len(rest) == 0 {
						_ = os.Remove(adminPath)
					}
				}
			}
			_ = filepath.WalkDir(uploadDir, func(path string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if !strings.HasSuffix(d.Name(), ".tmp") {
					return nil
				}
				info, ierr := d.Info()
				if ierr != nil || !info.ModTime().Before(cutoff) {
					return nil
				}
				if os.Remove(path) == nil {
					removedFiles++
				}
				return nil
			})
			fmt.Fprintf(cmd.OutOrStdout(), "清理完成：删除过期分片目录 %d 个，遗留 .tmp 文件 %d 个（保留最近 %d 天）\n", removedDirs, removedFiles, days)
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 1, "保留最近 N 天的临时文件/分片")
	cmd.Flags().StringVar(&root, "root", "storage", "storage 根目录")
	return cmd
}

// NewAdminCleanLogsCommand 构造 admin:clean-logs：删除 N 天前的管理员日志。
func NewAdminCleanLogsCommand(db *database.DB) *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:          "admin:clean-logs",
		Short:        "清理 N 天前的管理员操作日志",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if db == nil {
				return fmt.Errorf("admin:clean-logs: 未配置数据库连接（请设置 RISEGO_DATABASE_DSN）")
			}
			if days <= 0 {
				return fmt.Errorf("--days 必须大于 0")
			}
			cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
			r, err := db.Exec(cmd.Context(), `DELETE FROM "admin_log" WHERE "createtime" IS NOT NULL AND "createtime" < $1`, cutoff)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "已清理 %d 天前的管理员日志 %d 条\n", days, r.RowsAffected())
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "保留最近 N 天的日志")
	return cmd
}

var _ = context.Background
