package service

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// AttachmentService 附件元数据 CRUD；物理对象经对象存储提供者（local 或 S3）删除。
type AttachmentService struct {
	db        *database.DB
	uploadDir string
	store     *storage.Provider
}

// NewAttachmentService 构造附件服务。
func NewAttachmentService(db *database.DB) *AttachmentService {
	return &AttachmentService{db: db, uploadDir: "storage/uploads"}
}

// WithUploadDir 覆盖物理文件根目录（测试用；仅在未注入存储提供者时用于本地驱动）。
func (s *AttachmentService) WithUploadDir(dir string) *AttachmentService {
	if dir != "" {
		s.uploadDir = dir
	}
	return s
}

// WithStorage 注入对象存储提供者（由 bootstrap 按全局 config/storage.yaml 构造，前后台/API 共享）。
func (s *AttachmentService) WithStorage(p *storage.Provider) *AttachmentService {
	if p != nil {
		s.store = p
	}
	return s
}

// activeStore 返回当前存储提供者；未注入时回退为本地存储（测试场景）。
func (s *AttachmentService) activeStore(ctx context.Context) (*storage.Provider, error) {
	if s.store != nil {
		return s.store, nil
	}
	return storage.New(ctx, storage.Config{Driver: storage.DriverLocal, LocalRoot: s.uploadDir})
}

var attachmentListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"filename":   {Kind: query.KindText},
	"category":   {Kind: query.KindText},
	"mimetype":   {Kind: query.KindText},
	"storage":    {Kind: query.KindText},
	"imagetype":  {Kind: query.KindText},
	"admin_id":   {Kind: query.KindInt},
	"user_id":    {Kind: query.KindInt},
	"filesize":   {Kind: query.KindInt},
	"createtime": {Kind: query.KindTime},
}

// AttachmentListResult 附件分页列表。
type AttachmentListResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// List 分页查询附件。
func (s *AttachmentService) List(ctx context.Context, p query.Params) (*AttachmentListResult, error) {
	sql, err := query.Build(p, attachmentListFields, []string{"filename"}, "id", "desc")
	if err != nil {
		return nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	var total int64
	tr, err := s.db.Query(ctx, `SELECT count(*)::bigint FROM "attachment"`+where, sql.Args...)
	if err != nil {
		return nil, dberr.Wrap(err, "统计附件失败")
	}
	if tr.Next() {
		if err := tr.Scan(&total); err != nil {
			tr.Close()
			return nil, dberr.Wrap(err, "读取附件数量失败")
		}
	}
	tr.Close()
	if err := tr.Err(); err != nil {
		return nil, err
	}

	args := append([]any{}, sql.Args...)
	lp := addArg(&args, sql.Limit)
	op := addArg(&args, sql.Offset)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("category",''),COALESCE("admin_id",0),COALESCE("user_id",0),COALESCE("url",''),
		COALESCE("imagewidth",0),COALESCE("imageheight",0),COALESCE("imagetype",''),COALESCE("imageframes",0),COALESCE("filename",''),
		COALESCE("filesize",0),COALESCE("mimetype",''),COALESCE("extparam",''),"createtime","updatetime","uploadtime",
		COALESCE("storage",'local'),COALESCE("sha1",'') FROM "attachment"`+where+` ORDER BY `+sql.OrderBy+`, "id" DESC LIMIT `+lp+` OFFSET `+op, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询附件失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		var id, adminID, userID, filesize int64
		var width, height, frames int
		var category, url, imageType, filename, mimetype, extparam, storage, sha1 string
		var ct, ut, uploadTime *time.Time
		if err := rows.Scan(&id, &category, &adminID, &userID, &url, &width, &height, &imageType, &frames, &filename,
			&filesize, &mimetype, &extparam, &ct, &ut, &uploadTime, &storage, &sha1); err != nil {
			return nil, dberr.Wrap(err, "读取附件失败")
		}
		out = append(out, map[string]any{
			"id": id, "category": category, "admin_id": adminID, "user_id": userID, "url": url,
			"imagewidth": width, "imageheight": height, "imagetype": imageType, "imageframes": frames,
			"filename": filename, "filesize": filesize, "mimetype": mimetype, "extparam": extparam,
			"createtime": unixOrNil(ct), "updatetime": unixOrNil(ut), "uploadtime": unixOrNil(uploadTime),
			"storage": storage, "sha1": sha1,
		})
	}
	return &AttachmentListResult{Total: total, Rows: out}, rows.Err()
}

// EditInput 附件可编辑元数据。
type EditInput struct {
	Filename string
	Category string
	ExtParam string
}

// Edit 修改附件元数据（仅 filename/category/extparam）。
func (s *AttachmentService) Edit(ctx context.Context, id int64, in EditInput) error {
	in.Filename = strings.TrimSpace(in.Filename)
	in.Category = strings.TrimSpace(in.Category)
	in.ExtParam = strings.TrimSpace(in.ExtParam)
	if in.Filename == "" || len([]rune(in.Filename)) > 100 {
		return errs.NewError("attachment.invalid", "文件名不能为空且不超过100个字符")
	}
	if len(in.Category) > 50 || len(in.ExtParam) > 255 {
		return errs.NewError("attachment.invalid", "参数长度超出限制")
	}
	r, err := s.db.Exec(ctx, `UPDATE "attachment" SET "filename"=$1,"category"=$2,"extparam"=$3,"updatetime"=$4 WHERE "id"=$5`,
		in.Filename, in.Category, in.ExtParam, time.Now().UTC(), id)
	if err != nil {
		return dberr.Wrap(err, "保存附件失败")
	}
	if r.RowsAffected() == 0 {
		return errs.NewError("not_found", "未找到记录")
	}
	return nil
}

// Classify 批量移动附件分类。
func (s *AttachmentService) Classify(ctx context.Context, ids []int64, category string) (int64, error) {
	category = strings.TrimSpace(category)
	if len(category) > 50 {
		return 0, errs.NewError("attachment.invalid", "分类长度不能超过50个字符")
	}
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	r, err := s.db.Exec(ctx, `UPDATE "attachment" SET "category"=$1,"updatetime"=$2 WHERE "id" = ANY($3::bigint[])`,
		category, time.Now().UTC(), ids)
	if err != nil {
		return 0, dberr.Wrap(err, "移动附件分类失败")
	}
	return r.RowsAffected(), nil
}

// attachmentLockKey 返回附件对象维度的事务级 advisory lock 键（与上传写入保持同一键）。
func attachmentLockKey(storageName, url string) string {
	return storageName + "|" + url
}

// Del 删除附件记录；同一 url 无其他记录引用时按记录所属存储驱动删除物理对象。
// 删除、引用统计与物理对象清理在事务内完成，并按 storage+url 获取 advisory lock，
// 与内容寻址上传串行化，避免并发上传同名对象时出现记录指向已删除对象的 TOCTOU。
func (s *AttachmentService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	prov, perr := s.activeStore(ctx)
	if perr != nil {
		slog.Warn("初始化附件存储失败，跳过物理对象清理", "err", perr)
		prov = nil
	}
	type attachmentRef struct{ url, storage string }
	var deleted int64
	err := s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		rows, err := tx.Query(ctx, `SELECT COALESCE("url",''),COALESCE("storage",'local') FROM "attachment"
			WHERE "id" = ANY($1::bigint[]) ORDER BY "url", "storage" FOR UPDATE`, ids)
		if err != nil {
			return dberr.Wrap(err, "查询附件失败")
		}
		refs := make([]attachmentRef, 0, len(ids))
		seen := map[string]bool{}
		for rows.Next() {
			var u, storageName string
			if err := rows.Scan(&u, &storageName); err != nil {
				rows.Close()
				return dberr.Wrap(err, "读取附件失败")
			}
			storageName = strings.ToLower(strings.TrimSpace(storageName))
			if storageName == "" {
				storageName = storage.DriverLocal
			}
			if u == "" {
				continue
			}
			k := attachmentLockKey(storageName, u)
			if !seen[k] {
				seen[k] = true
				refs = append(refs, attachmentRef{url: u, storage: storageName})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return dberr.Wrap(err, "读取附件失败")
		}
		// 固定顺序获取对象级锁，避免多条删除语句互相死锁。
		lockKeys := make([]string, 0, len(refs))
		for _, ref := range refs {
			lockKeys = append(lockKeys, attachmentLockKey(ref.storage, ref.url))
		}
		sort.Strings(lockKeys)
		for _, key := range lockKeys {
			if _, lerr := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); lerr != nil {
				return dberr.Wrap(lerr, "锁定附件对象失败")
			}
		}
		r, derr := tx.Exec(ctx, `DELETE FROM "attachment" WHERE "id" = ANY($1::bigint[])`, ids)
		if derr != nil {
			return dberr.Wrap(derr, "删除附件失败")
		}
		deleted = r.RowsAffected()
		if prov == nil || len(refs) == 0 {
			return nil
		}
		needed := make([]string, 0, len(refs))
		seenURL := map[string]bool{}
		for _, ref := range refs {
			if strings.HasPrefix(ref.url, "/uploads/") && !seenURL[ref.url] {
				seenURL[ref.url] = true
				needed = append(needed, ref.url)
			}
		}
		remaining := map[string]int64{}
		countOK := true
		if len(needed) > 0 {
			crefs, cerr := tx.Query(ctx, `SELECT "url",count(*)::bigint FROM "attachment" WHERE "url" = ANY($1::text[]) GROUP BY "url"`, needed)
			if cerr != nil {
				slog.Warn("统计附件引用失败，跳过物理对象清理", "err", cerr)
				countOK = false
			} else {
				for crefs.Next() {
					var u string
					var n int64
					if err := crefs.Scan(&u, &n); err != nil {
						slog.Warn("读取附件引用统计失败，跳过物理对象清理", "err", err)
						countOK = false
						break
					}
					remaining[u] = n
				}
				if err := crefs.Err(); err != nil {
					slog.Warn("读取附件引用统计失败，跳过物理对象清理", "err", err)
					countOK = false
				}
				crefs.Close()
			}
		}
		for _, ref := range refs {
			if !countOK || !strings.HasPrefix(ref.url, "/uploads/") {
				continue
			}
			if remaining[ref.url] > 0 {
				continue
			}
			st, ok := prov.Store(ref.storage)
			if !ok {
				slog.Warn("附件所属存储驱动未配置，跳过物理对象清理", "storage", ref.storage)
				continue
			}
			key := strings.TrimPrefix(ref.url, "/uploads/")
			if derr := st.Delete(ctx, key); derr != nil {
				slog.Warn("删除附件物理对象失败", "storage", ref.storage, "url", ref.url, "err", derr)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
