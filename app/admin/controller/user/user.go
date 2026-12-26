package user

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2"
)

// UserController 会员管理接口（不提供新增）。
type UserController struct {
	users *cservice.UserService
}

// NewUserController 构造会员控制器。
func NewUserController(users *cservice.UserService) *UserController {
	return &UserController{users: users}
}

// Index GET /user/user/index 会员分页列表（支持 keyField 时转 selectpage）。
func (ctl *UserController) Index(c *risego.Context) error {
	ctx := c.Request().Context()
	if kf := c.Query("keyField"); kf != "" {
		total, rows, err := ctl.users.SelectPage(ctx, kf, c.Query("keyValue"), c.QueryInt("page", 1), c.QueryInt("limit", 10))
		if err != nil {
			return response.Error(c, err)
		}
		return response.Table(c, total, rows)
	}
	res, err := ctl.users.List(ctx, query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

type userRowReq struct {
	GroupID        int64  `json:"group_id"`
	Username       string `json:"username"`
	Nickname       string `json:"nickname"`
	Password       string `json:"password"`
	Email          string `json:"email"`
	Mobile         string `json:"mobile"`
	Avatar         string `json:"avatar"`
	Level          int    `json:"level"`
	Gender         int    `json:"gender"`
	Birthday       string `json:"birthday"`
	Bio            string `json:"bio"`
	Money          string `json:"money"`
	Score          int    `json:"score"`
	Successions    int    `json:"successions"`
	MaxSuccessions int    `json:"maxsuccessions"`
	PrevTime       string `json:"prevtime"`
	LoginTime      string `json:"logintime"`
	LoginIP        string `json:"loginip"`
	LogFailure     int    `json:"loginfailure"`
	JoinIP         string `json:"joinip"`
	JoinTime       string `json:"jointime"`
	Status         string `json:"status"`
}

// Edit GET 返回会员与会员组；POST 保存会员。
func (ctl *UserController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if c.Request().Method == http.MethodGet {
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, groups, err := ctl.users.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row, "groups": groups})
	}
	var req struct {
		ID  int64      `json:"id"`
		Row userRowReq `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if id <= 0 {
		id = req.ID
	}
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	r := req.Row
	service.SetOperationTitle(c, "编辑会员")
	if err := ctl.users.EditSave(ctx, id, cservice.UserEditInput{
		GroupID: r.GroupID, Username: r.Username, Nickname: r.Nickname, Password: r.Password, Email: r.Email,
		Mobile: r.Mobile, Avatar: r.Avatar, Level: r.Level, Gender: r.Gender, Birthday: r.Birthday, Bio: r.Bio,
		Money: r.Money, Score: r.Score, Successions: r.Successions, MaxSuccessions: r.MaxSuccessions,
		PrevTime: r.PrevTime, LoginTime: r.LoginTime, LoginIP: r.LoginIP, LogFailure: r.LogFailure,
		JoinIP: r.JoinIP, JoinTime: r.JoinTime, Status: r.Status,
	}); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /user/user/del 删除会员（日志保留历史）。
func (ctl *UserController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "删除会员")
	if _, err := ctl.users.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /user/user/multi 批量启用/禁用。
func (ctl *UserController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Status string          `json:"status"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	status := req.Status
	if status == "" {
		if pm := parseParams(req.Params); pm != nil {
			if v, ok := pm["status"].(string); ok {
				status = v
			}
		}
	}
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "批量更新会员")
	if _, err := ctl.users.Multi(c.Request().Context(), ids, status); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Adjust POST /user/user/adjust 余额/积分调整（事务 + 变动日志）。
func (ctl *UserController) Adjust(c *risego.Context) error {
	var req struct {
		ID    int64  `json:"id"`
		Money string `json:"money"`
		Score int64  `json:"score"`
		Memo  string `json:"memo"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	id := req.ID
	if qid := c.QueryInt64("id", 0); qid > 0 {
		id = qid
	}
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "调整会员余额/积分")
	res, err := ctl.users.Adjust(c.Request().Context(), cservice.AdjustInput{
		UserID: id, MoneyDelta: req.Money, ScoreDelta: req.Score, Memo: req.Memo,
	})
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", res)
}
