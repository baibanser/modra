package cms

import (
	"strings"
	"sync"
	"testing"
)

func TestPublicHTMLHelpers(t *testing.T) {
	if slug, ok := StripHTMLSuffix("news.html"); !ok || slug != "news" {
		t.Fatalf("StripHTMLSuffix news.html = %q,%v", slug, ok)
	}
	if _, ok := StripHTMLSuffix("news"); ok {
		t.Fatal("无 .html 后缀应拒绝")
	}
	if _, ok := StripHTMLSuffix(".html"); ok {
		t.Fatal("空主体应拒绝")
	}
	if got := ChannelURL(Channel{ID: 3, Diyname: "news"}); got != "/c/news.html" {
		t.Fatalf("ChannelURL diyname = %q", got)
	}
	if got := ChannelURL(Channel{ID: 3}); got != "/c/3.html" {
		t.Fatalf("ChannelURL id = %q", got)
	}
	if got := ChannelPageURL(Channel{ID: 3, Diyname: "news"}, 2); got != "/c/news/2.html" {
		t.Fatalf("ChannelPageURL = %q", got)
	}
	if got := ChannelPageURL(Channel{ID: 3, Diyname: "news"}, 1); got != "/c/news.html" {
		t.Fatalf("ChannelPageURL page1 = %q", got)
	}
	if got := ArchiveURL(9); got != "/article/9.html" {
		t.Fatalf("ArchiveURL = %q", got)
	}
	if got := TagURL("技术"); !strings.HasPrefix(got, "/tag/") || !strings.HasSuffix(got, ".html") {
		t.Fatalf("TagURL = %q", got)
	}
	if got := TagPageURL("技术", 2); !strings.HasSuffix(got, "/2.html") {
		t.Fatalf("TagPageURL = %q", got)
	}
	if got := SearchURL(); got != "/search.html" {
		t.Fatalf("SearchURL = %q", got)
	}
}

func TestSanitizeHTML(t *testing.T) {
	raw := `<p onclick="evil()">hi<script>alert(1)</script></p><img src="/uploads/a.png" onerror="bad()"><a href="javascript:alert(1)">x</a>`
	got := SanitizeHTML(raw)
	if strings.Contains(strings.ToLower(got), "<script") || strings.Contains(strings.ToLower(got), "onerror") ||
		strings.Contains(strings.ToLower(got), "onclick") || strings.Contains(strings.ToLower(got), "javascript:") {
		t.Fatalf("清洗后仍含危险内容: %s", got)
	}
	if !strings.Contains(got, `/uploads/a.png`) {
		t.Fatalf("应保留站内图片: %s", got)
	}
}

// TestSanitizeHTMLConcurrent 验证并发调用无数据竞争（配合 go test -race）。
func TestSanitizeHTMLConcurrent(t *testing.T) {
	const workers = 32
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				out := SanitizeHTML(`<p onclick="x()">hi<script>alert(1)</script><a href="javascript:evil()">a</a></p>`)
				if strings.Contains(strings.ToLower(out), "<script") || strings.Contains(strings.ToLower(out), "javascript:") {
					t.Errorf("并发清洗输出含危险内容: %s", out)
					return
				}
			}
		}()
	}
	wg.Wait()
}
