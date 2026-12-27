package service

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// UploadService 处理普通/分片上传、内容去重与 attachment 落库。
// 文件写入经对象存储提供者（local 写 storage/uploads，s3 写 S3 兼容对象存储）；
// 分片临时目录始终位于本地 storage/chunks。
type UploadService struct {
	db        *database.DB
	cfg       settings.UploadConfig
	cfgSvc    *ConfigService
	uploadDir string
	chunkDir  string
	store     *storage.Provider
	now       func() time.Time

	cleanMu     sync.Mutex
	lastCleanup time.Time

	chunkMu    sync.Mutex
	chunkSizes map[string]int64

	chunkOps [64]sync.Mutex
}

// NewUploadService 构造上传服务。
func NewUploadService(db *database.DB, cfg settings.UploadConfig, cfgSvc *ConfigService) *UploadService {
	return &UploadService{
		db: db, cfg: cfg, cfgSvc: cfgSvc,
		uploadDir: "storage/uploads", chunkDir: "storage/chunks", now: time.Now,
		chunkSizes: map[string]int64{},
	}
}

// WithStorage 注入对象存储提供者（由 bootstrap 按全局 config/storage.yaml 构造，前后台/API 共享）。
func (s *UploadService) WithStorage(p *storage.Provider) *UploadService {
	if p != nil {
		s.store = p
	}
	return s
}

// WithDirs 覆盖存储目录（测试/部署用）；未注入提供者时使用本地驱动写入 uploadDir。
func (s *UploadService) WithDirs(uploadDir, chunkDir string) *UploadService {
	if uploadDir != "" {
		s.uploadDir = uploadDir
		s.store = nil
	}
	if chunkDir != "" {
		s.chunkDir = chunkDir
		s.chunkMu.Lock()
		s.chunkSizes = map[string]int64{}
		s.chunkMu.Unlock()
	}
	return s
}

// activeStore 返回当前存储提供者；未注入时回退为本地存储（测试/单测场景）。
func (s *UploadService) activeStore(ctx context.Context) (*storage.Provider, error) {
	if s.store != nil {
		return s.store, nil
	}
	p, err := storage.New(ctx, storage.Config{Driver: storage.DriverLocal, LocalRoot: s.uploadDir})
	if err != nil {
		return nil, dberr.Wrap(err, "初始化本地存储失败")
	}
	return p, nil
}

// WithClock 注入时间源（测试用）。
func (s *UploadService) WithClock(now func() time.Time) *UploadService {
	if now != nil {
		s.now = now
	}
	return s
}

// UploadResult 上传返回。
type UploadResult struct {
	ID      int64  `json:"id"`
	URL     string `json:"url"`
	FullURL string `json:"fullurl"`
}

func uploadFail(msg string) error { return errs.NewError("upload.invalid", msg) }

var imageExts = map[string]bool{"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true, "bmp": true}

// Upload 校验并保存单文件（data 为完整文件内容）。
func (s *UploadService) Upload(ctx context.Context, data []byte, filename, extparam, category string, adminID, userID int64) (*UploadResult, error) {
	if len(data) == 0 {
		return nil, uploadFail("上传文件不能为空")
	}
	return s.uploadSeekable(ctx, bytes.NewReader(data), int64(len(data)), "", filename, extparam, category, adminID, userID)
}

// UploadStream 以可回滚读取流保存单文件（避免控制器把大文件整体读入内存副本）。
func (s *UploadService) UploadStream(ctx context.Context, r io.ReadSeeker, size int64, filename, extparam, category string, adminID, userID int64) (*UploadResult, error) {
	if r == nil || size <= 0 {
		return nil, uploadFail("上传文件不能为空")
	}
	return s.uploadSeekable(ctx, r, size, "", filename, extparam, category, adminID, userID)
}

func (s *UploadService) uploadSeekable(ctx context.Context, r io.ReadSeeker, size int64, knownHash, filename, extparam, category string, adminID, userID int64) (*UploadResult, error) {
	if size <= 0 {
		return nil, uploadFail("上传文件不能为空")
	}
	if size > s.cfg.MaxSize {
		return nil, uploadFail("文件大小超出限制")
	}
	if len([]rune(category)) > 50 {
		return nil, uploadFail("分类长度不能超过50个字符")
	}
	if len([]rune(extparam)) > 255 {
		return nil, uploadFail("透传参数长度不能超过255个字符")
	}
	base := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(base), "."))
	if ext == "" || !s.cfg.AllowedExts()[ext] {
		return nil, uploadFail("不支持的文件类型")
	}
	head := make([]byte, 512)
	n, rerr := io.ReadFull(r, head)
	if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
		return nil, dberr.Wrap(rerr, "读取上传文件失败")
	}
	mime := http.DetectContentType(head[:n])
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, dberr.Wrap(err, "读取上传文件失败")
	}
	width, height, imageType, frames := 0, 0, "", 0
	if imageExts[ext] {
		cfg, format, err := image.DecodeConfig(r)
		if err != nil {
			return nil, uploadFail("图片文件格式不正确")
		}
		width, height, imageType = cfg.Width, cfg.Height, format
		if format == "gif" {
			frames = 1
		}
	} else {
		imageType = ext
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, dberr.Wrap(err, "读取上传文件失败")
	}
	hash := knownHash
	if hash == "" {
		h := sha1.New()
		n, cerr := io.Copy(h, io.LimitReader(r, s.cfg.MaxSize+1))
		if cerr != nil {
			return nil, dberr.Wrap(cerr, "读取上传文件失败")
		}
		if n > s.cfg.MaxSize {
			return nil, uploadFail("文件大小超出限制")
		}
		if n == 0 {
			return nil, uploadFail("上传文件不能为空")
		}
		// 以实际读取字节数为准，避免 multipart 头声明大小与实际不一致导致 filesize 失真。
		size = n
		hash = hex.EncodeToString(h.Sum(nil))
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, dberr.Wrap(err, "读取上传文件失败")
	}
	now := s.now().UTC()
	dateDir := now.In(beijing()).Format("20060102")
	key := dateDir + "/" + hash + "." + ext
	rel := "/uploads/" + key
	st, err := s.activeStore(ctx)
	if err != nil {
		return nil, err
	}
	// 内容寻址命名天然去重：对象已存在（同内容同扩展名）时无需重复写入。
	// 对象存在性检查、写入与附件入库在同一事务内，并按 storage+url 获取 advisory lock，
	// 与附件删除的物理对象清理串行化，避免并发删/传产生悬空引用。
	var id int64
	err = s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		lockKey := st.Driver() + "|" + rel
		if _, lerr := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lockKey); lerr != nil {
			return dberr.Wrap(lerr, "锁定上传对象失败")
		}
		if exists, existsErr := st.Exists(ctx, key); existsErr != nil || !exists {
			if err := st.Put(ctx, key, r, storage.WithContentType(mime), storage.WithMaxBytes(s.cfg.MaxSize)); err != nil {
				return dberr.Wrap(err, "保存上传文件失败")
			}
		}
		name := truncate(base, 100)
		rows, err := tx.Query(ctx, `INSERT INTO "attachment"
			("category","admin_id","user_id","url","imagewidth","imageheight","imagetype","imageframes","filename","filesize","mimetype","extparam","createtime","updatetime","uploadtime","storage","sha1")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13,$13,$14,$15) RETURNING "id"`,
			category, adminID, userID, rel, width, height, imageType, frames, name, size, mime, extparam, now, st.Driver(), hash)
		if err != nil {
			return dberr.Wrap(err, "写入附件记录失败")
		}
		defer rows.Close()
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return dberr.Wrap(err, "写入附件记录失败")
			}
			return errs.NewError("internal_error", "写入附件记录失败")
		}
		if err := rows.Scan(&id); err != nil {
			return dberr.Wrap(err, "读取附件 ID 失败")
		}
		if err := rows.Err(); err != nil {
			return dberr.Wrap(err, "写入附件记录失败")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	full := rel
	cdn := ""
	if s.cfgSvc != nil {
		if site, cerr := s.cfgSvc.All(ctx); cerr == nil {
			cdn = strings.TrimRight(strings.TrimSpace(site["cdnurl"]), "/")
		}
	}
	if cdn != "" {
		full = cdn + rel
	} else if st.Driver() == storage.DriverS3 {
		// 未配置 cdnurl 时按 S3 驱动解析：配置 PublicBaseURL 直接拼接，否则生成预签名 URL。
		if u, uerr := st.URL(ctx, key); uerr == nil && u != "" {
			full = u
		}
	}
	return &UploadResult{ID: id, URL: rel, FullURL: full}, nil
}

var chunkIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// ChunkInput 分片上传入参。
type ChunkInput struct {
	ChunkID    string
	ChunkIndex int
	ChunkCount int
	Filename   string
	Action     string // "" / "merge" / "clean"
	Data       []byte // 当前分片内容（clean 时可空）
	ExtParam   string
	Category   string
	AdminID    int64
}

// chunkMaxTotal 分片临时目录保留时长；超过后在下一次分片上传时惰性清理。
const chunkMaxTotal = 24 * time.Hour

// chunkSizeKey 按管理员与分片标识隔离累计大小缓存，避免跨用户同名 chunkid 串扰。
func chunkSizeKey(adminID int64, chunkID string) string {
	return strconv.FormatInt(adminID, 10) + "|" + chunkID
}

// lockChunkOp 按分片目录维度获取条带互斥锁，串行化同一分片的写入/合并/清理。
func (s *UploadService) lockChunkOp(adminID int64, chunkID string) func() {
	key := chunkSizeKey(adminID, chunkID)
	h := uint32(2166136261)
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	mu := &s.chunkOps[h%uint32(len(s.chunkOps))]
	mu.Lock()
	return mu.Unlock
}

// UploadChunk 处理分片上传：保存分片；action=merge 时校验齐全后合并并走普通上传；action=clean 清理临时目录。
// 分片目录按管理员 ID 隔离（storage/chunks/<admin_id>/<chunk_id>），不允许跨管理员覆盖/合并/清理他人分片。
func (s *UploadService) UploadChunk(ctx context.Context, in ChunkInput) (*UploadResult, error) {
	if !s.cfg.Chunking {
		return nil, uploadFail("未开启分片上传")
	}
	if in.AdminID <= 0 {
		return nil, uploadFail("管理员身份非法")
	}
	if !chunkIDRe.MatchString(in.ChunkID) {
		return nil, uploadFail("分片标识非法")
	}
	s.maybeCleanStaleChunks()
	dir := filepath.Join(s.chunkDir, strconv.FormatInt(in.AdminID, 10), in.ChunkID)
	sizeKey := chunkSizeKey(in.AdminID, in.ChunkID)
	unlock := s.lockChunkOp(in.AdminID, in.ChunkID)
	defer unlock()
	switch in.Action {
	case "clean":
		s.dropChunkSize(sizeKey)
		_ = os.RemoveAll(dir)
		return &UploadResult{}, nil
	case "merge":
		if in.ChunkCount <= 0 || in.ChunkCount > 10000 {
			return nil, uploadFail("分片数量非法")
		}
		tmp, err := os.CreateTemp(dir, ".merge-*.tmp")
		if err != nil {
			return nil, uploadFail("分片缺失，请重新上传")
		}
		tmpName := tmp.Name()
		defer func() {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}()
		hasher := sha1.New()
		var total int64
		for i := 0; i < in.ChunkCount; i++ {
			partPath := filepath.Join(dir, chunkFileName(i))
			info, serr := os.Stat(partPath)
			if serr != nil || !info.Mode().IsRegular() {
				return nil, uploadFail("分片缺失，请重新上传")
			}
			if total+info.Size() > s.cfg.MaxSize {
				return nil, uploadFail("文件大小超出限制")
			}
			part, oerr := os.Open(partPath)
			if oerr != nil {
				return nil, uploadFail("分片缺失，请重新上传")
			}
			n, cerr := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(part, info.Size()+1))
			_ = part.Close()
			if cerr != nil {
				return nil, dberr.Wrap(cerr, "读取分片失败")
			}
			if n != info.Size() {
				return nil, uploadFail("分片不完整，请重新上传")
			}
			total += n
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return nil, dberr.Wrap(err, "读取合并临时文件失败")
		}
		res, err := s.uploadSeekable(ctx, tmp, total, hex.EncodeToString(hasher.Sum(nil)), in.Filename, in.ExtParam, in.Category, in.AdminID, 0)
		if err == nil {
			s.dropChunkSize(sizeKey)
			_ = os.RemoveAll(dir)
		}
		return res, err
	default:
		if in.ChunkCount <= 0 || in.ChunkCount > 10000 || in.ChunkIndex < 0 || in.ChunkIndex >= in.ChunkCount {
			return nil, uploadFail("分片序号非法")
		}
		s.chunkMu.Lock()
		defer s.chunkMu.Unlock()
		// 同一分片目录累计大小不得超过单文件上限，避免分片未合并前被无限写入撑满磁盘。
		current, ok := s.chunkSizes[sizeKey]
		if !ok {
			current = chunkDirSize(dir)
		}
		target := filepath.Join(dir, chunkFileName(in.ChunkIndex))
		oldSize := int64(0)
		if info, statErr := os.Stat(target); statErr == nil {
			oldSize = info.Size()
		}
		nextSize := current - oldSize + int64(len(in.Data))
		if nextSize > s.cfg.MaxSize {
			return nil, uploadFail("文件大小超出限制")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, dberr.Wrap(err, "创建分片目录失败")
		}
		tmp, terr := os.CreateTemp(dir, ".chunk-*.tmp")
		if terr != nil {
			delete(s.chunkSizes, sizeKey)
			return nil, dberr.Wrap(terr, "写入分片失败")
		}
		tmpName := tmp.Name()
		writeErr := error(nil)
		if _, writeErr = tmp.Write(in.Data); writeErr == nil {
			writeErr = tmp.Close()
		} else {
			_ = tmp.Close()
		}
		if writeErr == nil {
			writeErr = os.Chmod(tmpName, 0o644)
		}
		if writeErr == nil {
			writeErr = os.Rename(tmpName, target)
		}
		if writeErr != nil {
			_ = os.Remove(tmpName)
			delete(s.chunkSizes, sizeKey)
			return nil, dberr.Wrap(writeErr, "写入分片失败")
		}
		s.chunkSizes[sizeKey] = nextSize
		return &UploadResult{}, nil
	}
}

func (s *UploadService) dropChunkSize(key string) {
	s.chunkMu.Lock()
	delete(s.chunkSizes, key)
	s.chunkMu.Unlock()
}

// chunkDirSize 统计分片目录内已有文件总字节数（目录不存在返回 0）。
func chunkDirSize(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// maybeCleanStaleChunks 至多每小时清理一次超过 24 小时未更新的分片目录。
func (s *UploadService) maybeCleanStaleChunks() {
	s.cleanMu.Lock()
	defer s.cleanMu.Unlock()
	now := s.now()
	if !s.lastCleanup.IsZero() && now.Sub(s.lastCleanup) < time.Hour {
		return
	}
	s.lastCleanup = now
	s.cleanStaleChunksLocked(now)
}

// CleanupExpiredChunks 启动期立即清理超过 24 小时未更新的分片目录（忽略每小时节流）。
func (s *UploadService) CleanupExpiredChunks() {
	s.cleanMu.Lock()
	defer s.cleanMu.Unlock()
	s.lastCleanup = s.now()
	s.cleanStaleChunksLocked(s.now())
}

func (s *UploadService) cleanStaleChunksLocked(now time.Time) {
	entries, err := os.ReadDir(s.chunkDir)
	if err != nil {
		return
	}
	for _, adminEntry := range entries {
		if !adminEntry.IsDir() {
			continue
		}
		adminPath := filepath.Join(s.chunkDir, adminEntry.Name())
		children, cerr := os.ReadDir(adminPath)
		if cerr != nil {
			continue
		}
		removedAny := false
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			info, ierr := child.Info()
			if ierr != nil || now.Sub(info.ModTime()) <= chunkMaxTotal {
				continue
			}
			unlock := s.lockChunkOpName(adminEntry.Name(), child.Name())
			_ = os.RemoveAll(filepath.Join(adminPath, child.Name()))
			unlock()
			s.dropChunkSize(adminEntry.Name() + "|" + child.Name())
			removedAny = true
		}
		// 清理空管理员目录；兼容历史扁平目录（目录内仅分片文件且自身超时）。
		if removedAny || len(children) == 0 {
			if rest, rerr := os.ReadDir(adminPath); rerr == nil && len(rest) == 0 {
				_ = os.Remove(adminPath)
				continue
			}
		}
		if info, ierr := adminEntry.Info(); ierr == nil && now.Sub(info.ModTime()) > chunkMaxTotal {
			hasSubDir := false
			for _, child := range children {
				if child.IsDir() {
					hasSubDir = true
					break
				}
			}
			if !hasSubDir {
				_ = os.RemoveAll(adminPath)
				s.dropChunkSize(adminEntry.Name())
			}
		}
	}
}

// lockChunkOpName 按目录名字符串获取分片操作条带锁（清理路径用）。
func (s *UploadService) lockChunkOpName(adminDir, chunkID string) func() {
	h := uint32(2166136261)
	key := adminDir + "|" + chunkID
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	mu := &s.chunkOps[h%uint32(len(s.chunkOps))]
	mu.Lock()
	return mu.Unlock
}

func chunkFileName(index int) string {
	return "chunk_" + itoa(index) + ".part"
}

// SortedChunkNames 仅用于调试/测试。
func SortedChunkNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func beijing() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

var errEmpty = errors.New("empty")

// ReadAllLimited 读取限长内容（供测试/复用）。
func ReadAllLimited(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errEmpty
	}
	return b, nil
}

// MaxSize 返回单文件大小上限（字节）。
func (s *UploadService) MaxSize() int64 { return s.cfg.MaxSize }
