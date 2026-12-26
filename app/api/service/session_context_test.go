package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baibanser/risego/v2"
)

// 会员身份经 Context.SetContext 写入后，c.Context 与 c.Request().Context() 必须同步；
// restore 后两者都应恢复为空（ADR-102/103）。
func TestWithIdentitySyncsRequestContext(t *testing.T) {
	var (
		gotIdentity        *Identity
		gotFromReqCtx      *Identity
		afterRestore       *Identity
		afterRestoreReqCtx *Identity
	)
	app := risego.New()
	app.Routes(func(r *risego.Router) {
		r.Get("/probe", func(c *risego.Context) error {
			restore := WithIdentity(c, &Identity{})
			gotIdentity = IdentityFrom(c)
			if c.Request().Context() != c.Context {
				t.Error("SetContext 后 Request().Context() 未与 c.Context 同步")
			}
			gotFromReqCtx, _ = c.Request().Context().Value(identityKey{}).(*Identity)
			restore()
			afterRestore = IdentityFrom(c)
			afterRestoreReqCtx, _ = c.Request().Context().Value(identityKey{}).(*Identity)
			return c.Success("ok", nil)
		})
	})
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	if gotIdentity == nil || gotFromReqCtx == nil || gotIdentity != gotFromReqCtx {
		t.Fatalf("身份未同步到 Request().Context(): c=%v req=%v", gotIdentity, gotFromReqCtx)
	}
	if afterRestore != nil || afterRestoreReqCtx != nil {
		t.Fatalf("restore 后身份应清除: c=%v req=%v", afterRestore, afterRestoreReqCtx)
	}
}
