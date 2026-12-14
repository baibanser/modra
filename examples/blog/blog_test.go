package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/orm"
	"github.com/modra-framework/modra/testkit"
)

func setupBlog(t *testing.T) *httptest.Server {
	t.Helper()
	db := testkit.NewDB(t)
	ctx := context.Background()
	if err := migration.RunCLI(ctx, db, []migration.Source{blogMigrationSource()}, []string{"migrate"}, io.Discard); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := testkit.NewApp(t,
		testkit.WithModules(newModule(db)),
		testkit.WithAppOptions(modra.DB("", db)),
	)
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func doJSON(t *testing.T, srv *httptest.Server, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func TestBlogCRUD(t *testing.T) {
	srv := setupBlog(t)

	resp, body := doJSON(t, srv, http.MethodPost, "/posts", `{"title":"hello","body":"world"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", resp.StatusCode, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID < 1 {
		t.Fatalf("id = %d", created.ID)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", resp.StatusCode, body)
	}
	var page orm.Page[Post]
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Title != "hello" || page.Total != 1 {
		t.Fatalf("page = %#v", page)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts/"+itoa(created.ID), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("show status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodPut, "/posts/"+itoa(created.ID), `{"title":"updated","body":"body","published":true}`)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("update status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts/"+itoa(created.ID), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("show updated status = %d, body = %s", resp.StatusCode, body)
	}
	var post Post
	if err := json.Unmarshal(body, &post); err != nil {
		t.Fatal(err)
	}
	if post.Title != "updated" || !post.Published {
		t.Fatalf("post = %#v", post)
	}

	resp, body = doJSON(t, srv, http.MethodDelete, "/posts/"+itoa(created.ID), "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts/"+itoa(created.ID), "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("show deleted status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestBlogValidation(t *testing.T) {
	srv := setupBlog(t)

	resp, body := doJSON(t, srv, http.MethodPost, "/posts", `{"unknown":1}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodPost, "/posts", `{"title":"","body":"x"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("validation status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts/abc", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts?page=0", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid page status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, srv, http.MethodGet, "/posts/999", "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d, body = %s", resp.StatusCode, body)
	}
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
