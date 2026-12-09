package sources

import (
	"strings"
	"testing"
)

func TestFacebookPageIDFromURL(t *testing.T) {
	cases := []struct {
		url, want string
	}{
		{"https://www.facebook.com/profile.php?id=61583388442833", "61583388442833"},
		{"https://www.facebook.com/pages/TMR/123456789", "123456789"},
		{"https://www.facebook.com/somepage-987654321/", "987654321"},
	}
	for _, c := range cases {
		f := &Facebook{PageURL: c.url}
		if got := f.resolvePageID(); got != c.want {
			t.Errorf("resolvePageID(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

const fbGraphJSON = `{
  "data": [
    {
      "id": "61583388442833_111",
      "message": "Bài viết đầu tiên",
      "permalink_url": "https://www.facebook.com/61583388442833/posts/111",
      "created_time": "2026-12-09T01:02:03+0000",
      "full_picture": "https://scontent.example/pic.jpg"
    },
    {
      "id": "61583388442833_222",
      "permalink_url": "https://www.facebook.com/61583388442833/posts/222",
      "created_time": "2026-12-09T03:04:05+0000"
    }
  ]
}`

func TestParseGraphBody(t *testing.T) {
	posts, err := parseGraphBody(fbGraphJSON)
	if err != nil {
		t.Fatalf("parseGraphBody lỗi: %v", err)
	}
	if len(posts) != 2 {
		t.Fatalf("want 2 posts, got %d", len(posts))
	}
	p := posts[0]
	if p.ID != "61583388442833_111" || p.Text != "Bài viết đầu tiên" || p.Cover == "" {
		t.Errorf("post 1 sai: %+v", p)
	}
	if p.Published.IsZero() {
		t.Error("created_time không được parse")
	}
	if posts[1].Text != "" || posts[1].Cover != "" {
		t.Errorf("post 2 không được có text/cover: %+v", posts[1])
	}
}

func TestParseGraphBodyErrors(t *testing.T) {
	if _, err := parseGraphBody(`{"error":{"message":"An access token is required","code":104}}`); err == nil || !strings.Contains(err.Error(), "104") {
		t.Errorf("want error code 104, got %v", err)
	}
	if _, err := parseGraphBody(`{"data":[]}`); err == nil || !strings.Contains(err.Error(), "0 bài") {
		t.Errorf("want empty-data error, got %v", err)
	}
}

const fbMbasicHTML = `<html><body>
<div><div class="dq">
<div class="fcg"><div>Đây là bài viết thứ nhất có nội dung
<a href="/story.php?story_fbid=111&amp;id=61583388442833&amp;refid=17">Full Story</a></div></div>
<div><a href="/story.php?story_fbid=111&amp;id=61583388442833&amp;refid=17">Like</a> · <a href="#">Comment</a></div>
</div>
<div class="dq">
<div class="fcg"><div>Bài viết thứ hai với pfbid
<a href="/story.php?story_fbid=pfbid02abc&amp;id=61583388442833&amp;refid=17">Full Story</a></div></div>
</div>
</div></body></html>`

func TestParseMbasic(t *testing.T) {
	posts := parseMbasic(fbMbasicHTML)
	if len(posts) != 2 {
		t.Fatalf("want 2 posts, got %d", len(posts))
	}
	p := posts[0]
	if p.ID != "61583388442833_111" {
		t.Errorf("postID sai: %q", p.ID)
	}
	if !strings.HasPrefix(p.URL, "https://www.facebook.com/permalink.php?") {
		t.Errorf("URL normalize sai: %q", p.URL)
	}
	if !strings.Contains(p.URL, "story_fbid=111") || !strings.Contains(p.URL, "id=61583388442833") {
		t.Errorf("URL thiếu param: %q", p.URL)
	}
	if !strings.HasPrefix(p.Text, "Đây là bài viết thứ nhất") {
		t.Errorf("text sai: %q", p.Text)
	}
	if strings.Contains(p.Text, "Like") || strings.Contains(p.Text, "Comment") {
		t.Errorf("text chứa marker: %q", p.Text)
	}
	if posts[1].ID != "61583388442833_pfbid02abc" {
		t.Errorf("pfbid postID sai: %q", posts[1].ID)
	}
	if !strings.HasPrefix(posts[1].Text, "Bài viết thứ hai") {
		t.Errorf("text post 2 sai: %q", posts[1].Text)
	}
}

func TestFacebookTitleFallback(t *testing.T) {
	p := fbPost{ID: "61583388442833_333", Text: ""}
	if got := p.title(); got != "Bài viết 61583388442833_333" {
		t.Errorf("title fallback sai: %q", got)
	}
	p.Text = strings.Repeat("x", 500)
	if got := p.title(); len([]rune(got)) > 121 {
		t.Errorf("title phải bị cắt: %d runes", len([]rune(got)))
	}
}
