package middleware

import (
	"time"

	"github.com/baibanser/modra/app/admin/model"
)

// modelAdmin 是 *model.Admin 的本地别名（避免中间件文件重复导入 model 时命名冲突）。
type modelAdmin = model.Admin

func nowUTC() time.Time { return time.Now().UTC() }
