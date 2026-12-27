package cms

import (
	"context"
	"sort"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const channelSelectSQL = `SELECT c."id",c."type",c."model_id",c."parent_id",COALESCE(c."name",'') AS name,
	COALESCE(c."image",'') AS image,COALESCE(c."flag",'') AS flag,COALESCE(c."seotitle",'') AS seotitle,
	COALESCE(c."keywords",'') AS keywords,COALESCE(c."description",'') AS description,COALESCE(c."diyname",'') AS diyname,
	COALESCE(c."outlink",'') AS outlink,COALESCE(c."linktype",'') AS linktype,COALESCE(c."linkid",0) AS linkid,
	COALESCE(c."items",0) AS items,COALESCE(c."weigh",0) AS weigh,COALESCE(c."channeltpl",'') AS channeltpl,
	COALESCE(c."listtpl",'') AS listtpl,COALESCE(c."showtpl",'') AS showtpl,COALESCE(c."pagesize",0) AS pagesize,
	COALESCE(c."vip",0) AS vip,COALESCE(c."listtype",0) AS listtype,COALESCE(c."iscontribute",0) AS iscontribute,
	COALESCE(c."isnav",1) AS isnav,COALESCE(c."isnewtab",0) AS isnewtab,
	COALESCE(to_char(c."createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char(c."updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	COALESCE(c."status",'normal') AS status,COALESCE(m."name",'') AS model_name
	FROM "cms_channel" c LEFT JOIN "cms_model" m ON m."id"=c."model_id"`

// ChannelFlat 返回按权重排序的栏目（已按授权范围过滤，不含树结构）。
func (s *Service) ChannelFlat(ctx context.Context, sc *Scope) ([]Channel, error) {
	rows, err := database.QueryAs[Channel](ctx, s.DB, channelSelectSQL+` ORDER BY c."weigh" DESC, c."id" ASC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询栏目失败")
	}
	out := make([]Channel, 0, len(rows))
	for _, ch := range rows {
		if sc != nil && !sc.All && !sc.ViewIDs[ch.ID] {
			continue
		}
		out = append(out, ch)
	}
	return out, nil
}

// ChannelTree 返回栏目树（授权范围内可见栏目 + 祖先），支持按模型/搜索过滤。
func (s *Service) ChannelTree(ctx context.Context, sc *Scope, modelID int64, search string) ([]*Channel, error) {
	flat, err := s.ChannelFlat(ctx, sc)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Channel, len(flat))
	for i := range flat {
		ch := flat[i]
		ch.Children = nil
		byID[ch.ID] = &ch
	}
	// 过滤（模型/搜索）后仍保留祖先链，避免命中子栏目丢失父级。
	keep := map[int64]bool{}
	search = strings.ToLower(strings.TrimSpace(search))
	if modelID <= 0 && search == "" {
		for id := range byID {
			keep[id] = true
		}
	} else {
		for id, ch := range byID {
			if modelID > 0 && ch.ModelID != modelID {
				continue
			}
			if search != "" && !strings.Contains(strings.ToLower(ch.Name), search) {
				continue
			}
			cur := id
			for i := 0; i < 64; i++ {
				if keep[cur] {
					break
				}
				keep[cur] = true
				parent, ok := byID[cur]
				if !ok || parent.ParentID <= 0 {
					break
				}
				cur = parent.ParentID
			}
		}
	}
	roots := make([]*Channel, 0, len(flat))
	for _, ch := range flat {
		if !keep[ch.ID] {
			continue
		}
		node := byID[ch.ID]
		if ch.ParentID > 0 {
			if p, ok := byID[ch.ParentID]; ok && keep[p.ID] && p.ID != node.ID {
				p.Children = append(p.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}
	sortChannelTree(roots)
	return roots, nil
}

func sortChannelTree(nodes []*Channel) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Weigh != nodes[j].Weigh {
			return nodes[i].Weigh > nodes[j].Weigh
		}
		return nodes[i].ID < nodes[j].ID
	})
	for _, n := range nodes {
		sortChannelTree(n.Children)
	}
}

// GetChannel 按 ID 返回栏目。
func (s *Service) GetChannel(ctx context.Context, id int64) (*Channel, error) {
	rows, err := database.QueryAs[Channel](ctx, s.DB, channelSelectSQL+` WHERE c."id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询栏目失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "栏目不存在")
	}
	return &rows[0], nil
}

// channelDescendants 返回指定栏目的全部后代 ID（含自身，防环）。
func (s *Service) channelDescendants(ctx context.Context, id int64) (map[int64]bool, error) {
	out := map[int64]bool{id: true}
	rows, err := s.DB.Query(ctx, `WITH RECURSIVE tree AS (
		SELECT "id", 1 AS depth FROM "cms_channel" WHERE "id"=$1
		UNION
		SELECT c."id", t.depth+1 FROM "cms_channel" c INNER JOIN tree t ON c."parent_id"=t."id" WHERE t.depth < 64
	) SELECT "id" FROM tree`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询子栏目失败")
	}
	defer rows.Close()
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			return nil, dberr.Wrap(err, "读取子栏目失败")
		}
		out[cid] = true
	}
	return out, rows.Err()
}

// SaveChannel 新增或编辑栏目（in.ID > 0 为编辑）。
func (s *Service) SaveChannel(ctx context.Context, sc *Scope, in ChannelSaveInput) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Diyname = strings.TrimSpace(in.Diyname)
	in.Type = strings.TrimSpace(in.Type)
	if in.Name == "" || len([]rune(in.Name)) > 30 {
		return 0, errs.NewError("cms.invalid", "栏目名称不能为空且不超过 30 字")
	}
	switch in.Type {
	case ChannelTypeChannel, ChannelTypeList, ChannelTypePage, ChannelTypeLink:
	default:
		return 0, errs.NewError("cms.invalid", "栏目类型非法")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return 0, errs.NewError("cms.invalid", "栏目状态非法")
	}
	if in.Type == ChannelTypeLink {
		if strings.TrimSpace(in.Outlink) == "" {
			return 0, errs.NewError("cms.invalid", "外链类型必须填写链接地址")
		}
		in.ModelID = 0
	}
	if in.Type == ChannelTypePage && in.LinkID > 0 {
		ok, err := s.pageExists(ctx, in.LinkID)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, errs.NewError("cms.invalid", "绑定的单页不存在")
		}
		in.LinkType = "page"
	}
	if in.Type == ChannelTypeList || in.Type == ChannelTypeChannel {
		if in.ModelID <= 0 {
			return 0, errs.NewError("cms.invalid", "列表/频道类型必须绑定模型")
		}
		if _, err := s.GetModel(ctx, in.ModelID); err != nil {
			return 0, errs.NewError("cms.invalid", "绑定的模型不存在")
		}
	}
	if in.ParentID < 0 {
		in.ParentID = 0
	}
	if in.ParentID > 0 {
		if _, err := s.GetChannel(ctx, in.ParentID); err != nil {
			return 0, errs.NewError("cms.invalid", "上级栏目不存在")
		}
		if sc != nil && !sc.All {
			if err := s.RequireChannel(sc, in.ParentID); err != nil {
				return 0, err
			}
		}
	} else if sc != nil && !sc.All && in.ID <= 0 {
		return 0, errs.NewError("cms.forbidden", "你没有权限操作该栏目")
	}
	if in.Diyname != "" {
		rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_channel" WHERE "diyname"=$1 AND "id"<>$2 LIMIT 1`, in.Diyname, in.ID)
		if err != nil {
			return 0, dberr.Wrap(err, "校验自定义名称失败")
		}
		exists := rows.Next()
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return 0, dberr.Wrap(iterErr, "校验自定义名称失败")
		}
		if exists {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
	}
	now := nowUTC()
	if in.ID > 0 {
		old, err := s.GetChannel(ctx, in.ID)
		if err != nil {
			return 0, err
		}
		if sc != nil {
			if err := s.RequireChannel(sc, old.ID); err != nil {
				return 0, err
			}
		}
		if in.ParentID > 0 {
			desc, err := s.channelDescendants(ctx, in.ID)
			if err != nil {
				return 0, err
			}
			if desc[in.ParentID] {
				return 0, errs.NewError("cms.invalid", "上级栏目不能是其自身或子栏目")
			}
		}
		_, err = s.DB.Exec(ctx, `UPDATE "cms_channel" SET "type"=$2,"model_id"=$3,"parent_id"=$4,"name"=$5,
			"image"=$6,"flag"=$7,"seotitle"=$8,"keywords"=$9,"description"=$10,"diyname"=$11,"outlink"=$12,
			"linktype"=$13,"linkid"=$14,"weigh"=$15,"channeltpl"=$16,"listtpl"=$17,"showtpl"=$18,"pagesize"=$19,
			"iscontribute"=$20,"isnav"=$21,"isnewtab"=$22,"updatetime"=$23,"status"=$24 WHERE "id"=$1`,
			in.ID, in.Type, in.ModelID, in.ParentID, in.Name, in.Image, in.Flag, in.SeoTitle, in.Keywords, in.Description,
			in.Diyname, in.Outlink, in.LinkType, in.LinkID, in.Weigh, in.ChannelTpl, in.ListTpl, in.ShowTpl, in.Pagesize,
			clamp01(in.IsContribute), clamp01(in.IsNav), clamp01(in.IsNewTab), now, in.Status)
		if err != nil {
			return 0, dberr.Wrap(err, "更新栏目失败")
		}
		s.InvalidatePublicChannelCache(ctx)
		return in.ID, nil
	}
	var id int64
	rows, err := s.DB.Query(ctx, `INSERT INTO "cms_channel" ("type","model_id","parent_id","name","image","flag","seotitle",
		"keywords","description","diyname","outlink","linktype","linkid","weigh","channeltpl","listtpl","showtpl","pagesize",
		"iscontribute","isnav","isnewtab","createtime","updatetime","status")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$22,$23) RETURNING "id"`,
		in.Type, in.ModelID, in.ParentID, in.Name, in.Image, in.Flag, in.SeoTitle, in.Keywords, in.Description,
		in.Diyname, in.Outlink, in.LinkType, in.LinkID, in.Weigh, in.ChannelTpl, in.ListTpl, in.ShowTpl, in.Pagesize,
		clamp01(in.IsContribute), clamp01(in.IsNav), clamp01(in.IsNewTab), now, in.Status)
	if err != nil {
		return 0, dberr.Wrap(err, "新增栏目失败")
	}
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, dberr.Wrap(err, "读取栏目 ID 失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, dberr.Wrap(err, "新增栏目失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return id, nil
}

func clamp01(v int64) int64 {
	if v != 0 {
		return 1
	}
	return 0
}

// DeleteChannels 删除栏目：存在子栏目或内容时拒绝；校验与删除在同一事务内完成。
func (s *Service) DeleteChannels(ctx context.Context, sc *Scope, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的栏目")
	}
	err := s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, id := range ids {
			if sc != nil {
				if err := s.RequireChannel(sc, id); err != nil {
					return err
				}
			}
			chRows, err := tx.Query(ctx, `SELECT 1 FROM "cms_channel" WHERE "id"=$1 FOR UPDATE`, id)
			if err != nil {
				return dberr.Wrap(err, "查询栏目失败")
			}
			exists := chRows.Next()
			iterErr := chRows.Err()
			chRows.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "查询栏目失败")
			}
			if !exists {
				return errs.NewError("cms.not_found", "栏目不存在")
			}
			children, err := countTx(ctx, tx, `SELECT count(*)::bigint FROM "cms_channel" WHERE "parent_id"=$1`, id)
			if err != nil {
				return dberr.Wrap(err, "校验子栏目失败")
			}
			if children > 0 {
				return errs.NewError("cms.invalid", "请先删除子栏目")
			}
			archives, err := countTx(ctx, tx, `SELECT count(*)::bigint FROM "cms_archives"
				WHERE "channel_id"=$1 OR $2 = ANY(string_to_array(COALESCE("channel_ids",''), ','))`, id, itoa64(id))
			if err != nil {
				return dberr.Wrap(err, "校验栏目内容失败")
			}
			if archives > 0 {
				return errs.NewError("cms.invalid", "栏目下存在内容，无法删除")
			}
		}
		for _, id := range ids {
			if _, err := tx.Exec(ctx, `DELETE FROM "cms_channel_admin" WHERE "channel_id"=$1`, id); err != nil {
				return dberr.Wrap(err, "删除栏目授权失败")
			}
			if _, err := tx.Exec(ctx, `DELETE FROM "cms_channel" WHERE "id"=$1`, id); err != nil {
				return dberr.Wrap(err, "删除栏目失败")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.InvalidatePublicChannelCache(ctx)
	return nil
}

// MultiUpdateChannel 批量更新栏目（weigh/status/iscontribute/isnav）。
func (s *Service) MultiUpdateChannel(ctx context.Context, sc *Scope, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的栏目")
	}
	sets := make([]string, 0, 5)
	args := make([]any, 0, 6)
	args = append(args, ids)
	idx := 2
	if v, ok := fields["weigh"]; ok {
		n := toInt64(v)
		sets = append(sets, `"weigh"=$`+itoa(idx))
		args = append(args, n)
		idx++
	}
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "状态非法")
		}
		sets = append(sets, `"status"=$`+itoa(idx))
		args = append(args, st)
		idx++
	}
	for _, key := range []string{"iscontribute", "isnav", "isnewtab"} {
		if v, ok := fields[key]; ok {
			sets = append(sets, `"`+key+`"=$`+itoa(idx))
			args = append(args, clamp01(toInt64(v)))
			idx++
		}
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	if sc != nil && !sc.All {
		for _, id := range ids {
			if err := s.RequireChannel(sc, id); err != nil {
				return err
			}
		}
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	_, err := s.DB.Exec(ctx, `UPDATE "cms_channel" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...)
	if err != nil {
		return dberr.Wrap(err, "批量更新栏目失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return nil
}

// ChannelAdminRow 是栏目授权列表行。
type ChannelAdminRow struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Nickname   string `json:"nickname"`
	ChannelIDs string `json:"channel_ids"`
	Count      int64  `json:"count"`
}

// ChannelAdminList 返回管理员及其已授权栏目 ID 集合。
func (s *Service) ChannelAdminList(ctx context.Context) ([]ChannelAdminRow, error) {
	rows, err := s.DB.Query(ctx, `SELECT a."id",COALESCE(a."username",''),COALESCE(a."nickname",''),
		COALESCE(string_agg(ca."channel_id"::text, ',' ORDER BY ca."channel_id"),'') AS channel_ids,
		count(ca."channel_id")::bigint AS cnt
		FROM "admin" a LEFT JOIN "cms_channel_admin" ca ON ca."admin_id"=a."id"
		WHERE a."status"='normal' GROUP BY a."id",a."username",a."nickname" ORDER BY a."id" ASC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询栏目授权失败")
	}
	defer rows.Close()
	out := make([]ChannelAdminRow, 0, 16)
	for rows.Next() {
		var r ChannelAdminRow
		if err := rows.Scan(&r.ID, &r.Username, &r.Nickname, &r.ChannelIDs, &r.Count); err != nil {
			return nil, dberr.Wrap(err, "读取栏目授权失败")
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ChannelAdminSelected 返回指定管理员已授权的栏目 ID。
func (s *Service) ChannelAdminSelected(ctx context.Context, adminID int64) ([]int64, error) {
	rows, err := s.DB.Query(ctx, `SELECT "channel_id" FROM "cms_channel_admin" WHERE "admin_id"=$1 ORDER BY "channel_id"`, adminID)
	if err != nil {
		return nil, dberr.Wrap(err, "查询栏目授权失败")
	}
	defer rows.Close()
	out := make([]int64, 0, 8)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, dberr.Wrap(err, "读取栏目授权失败")
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SaveChannelAdmin 保存管理员栏目授权（覆盖式）。
func (s *Service) SaveChannelAdmin(ctx context.Context, adminID int64, channelIDs []int64) error {
	if adminID <= 0 {
		return errs.NewError("cms.invalid", "管理员参数非法")
	}
	// 仅保留存在的栏目，去重。
	clean := make([]int64, 0, len(channelIDs))
	seen := map[int64]bool{}
	for _, id := range channelIDs {
		if id <= 0 || seen[id] {
			continue
		}
		ok, err := s.channelExists(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_channel_admin" WHERE "admin_id"=$1`, adminID); err != nil {
			return dberr.Wrap(err, "清空栏目授权失败")
		}
		for _, cid := range clean {
			if _, err := tx.Exec(ctx, `INSERT INTO "cms_channel_admin" ("admin_id","channel_id") VALUES ($1,$2)
				ON CONFLICT ("admin_id","channel_id") DO NOTHING`, adminID, cid); err != nil {
				return dberr.Wrap(err, "保存栏目授权失败")
			}
		}
		return nil
	})
}

func (s *Service) channelExists(ctx context.Context, id int64) (bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT 1 FROM "cms_channel" WHERE "id"=$1`, id)
	if err != nil {
		return false, dberr.Wrap(err, "查询栏目失败")
	}
	defer rows.Close()
	ok := rows.Next()
	return ok, rows.Err()
}

// RemoveChannelAdmin 移除管理员全部栏目授权。
func (s *Service) RemoveChannelAdmin(ctx context.Context, adminIDs []int64) error {
	if len(adminIDs) == 0 {
		return errs.NewError("cms.invalid", "请选择管理员")
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM "cms_channel_admin" WHERE "admin_id"=ANY($1::bigint[])`, adminIDs); err != nil {
		return dberr.Wrap(err, "移除栏目授权失败")
	}
	return nil
}

// GetPageContent 返回单页内容（栏目 page 类型联动），按栏目授权范围校验。
func (s *Service) GetPageContent(ctx context.Context, sc *Scope, pageID int64) (string, error) {
	chRows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_channel" WHERE "type"='page' AND "linkid"=$1 LIMIT 1`, pageID)
	if err != nil {
		return "", dberr.Wrap(err, "查询单页所属栏目失败")
	}
	var channelID int64
	if chRows.Next() {
		if err := chRows.Scan(&channelID); err != nil {
			chRows.Close()
			return "", dberr.Wrap(err, "读取单页所属栏目失败")
		}
	}
	chRows.Close()
	if err := chRows.Err(); err != nil {
		return "", dberr.Wrap(err, "读取单页所属栏目失败")
	}
	if err := s.RequireChannel(sc, channelID); err != nil {
		return "", err
	}
	rows, err := s.DB.Query(ctx, `SELECT COALESCE("content",'') FROM "cms_page" WHERE "id"=$1 AND "deletetime" IS NULL AND "status"='normal'`, pageID)
	if err != nil {
		return "", dberr.Wrap(err, "查询单页内容失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", dberr.Wrap(err, "查询单页内容失败")
		}
		return "", nil
	}
	var content string
	if err := rows.Scan(&content); err != nil {
		return "", dberr.Wrap(err, "读取单页内容失败")
	}
	return content, rows.Err()
}

// ChannelSelectOption 是栏目下拉选项。
type ChannelSelectOption struct {
	ID       int64  `json:"id"`
	ParentID int64  `json:"parent_id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	ModelID  int64  `json:"model_id"`
	Disabled bool   `json:"disabled"`
}

// ChannelSelectOptions 返回授权范围内的栏目下拉（外链类型禁用）。
func (s *Service) ChannelSelectOptions(ctx context.Context, sc *Scope, modelID int64) ([]ChannelSelectOption, error) {
	flat, err := s.ChannelFlat(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelSelectOption, 0, len(flat))
	for _, ch := range flat {
		if sc != nil && !sc.All && !sc.Allowed[ch.ID] {
			continue
		}
		if modelID > 0 && ch.ModelID != modelID {
			continue
		}
		def := ch.Type == ChannelTypeLink || ch.Type == ChannelTypePage
		out = append(out, ChannelSelectOption{ID: ch.ID, ParentID: ch.ParentID, Name: ch.Name, Type: ch.Type, ModelID: ch.ModelID, Disabled: def})
	}
	return out, nil
}
