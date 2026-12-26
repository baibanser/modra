package user

import (
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2"
)

// LogController 会员余额/积分变动日志接口。
type LogController struct {
	users *cservice.UserService
}

// NewLogController 构造日志控制器。
func NewLogController(users *cservice.UserService) *LogController {
	return &LogController{users: users}
}

// MoneyLogIndex GET /user/money_log/index 余额变动日志。
func (ctl *LogController) MoneyLogIndex(c *risego.Context) error {
	total, rows, err := ctl.users.MoneyLogList(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// ScoreLogIndex GET /user/score_log/index 积分变动日志。
func (ctl *LogController) ScoreLogIndex(c *risego.Context) error {
	total, rows, err := ctl.users.ScoreLogList(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}
