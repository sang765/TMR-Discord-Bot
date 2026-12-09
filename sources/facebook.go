package sources

// Facebook fetches posts của một Page Facebook (vd profile.php?id=6158...).
//
// Scraping nặc danh đã bị chặn (verify 2026-12-09: www + mbasic đều login-wall
// qua r.jina.ai, RSSHub public 403), nên fetcher chạy theo 2 đường có
// credential, thử theo thứ tự:
//  1. Graph API — access_token (ổn định nhất: Page/User token có quyền
//     pages_read_engagement).
//  2. mbasic.facebook.com + cookie tài khoản cá nhân ("c_user=...; xs=...").
//
// Không có credential nào → fetch lỗi với hướng dẫn rõ ràng (probe báo FAIL,
// không âm thầm).

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Facebook struct {
	PageURL string // https://www.facebook.com/profile.php?id=6158...
	PageID  string // override thủ công (thường để trống, tự tách từ URL)
	Token   string // Graph API access token (optional)
	Cookie  string // cookie mbasic "c_user=...; xs=..." (optional)
	Store   SeenStore
}

func (f *Facebook) Name() string { return "Facebook" }

func (f *Facebook) SeedKey() string { return "fb:" + f.resolvePageID() }

type fbPost struct {
	ID        string
	URL       string
	Text      string
	Cover     string
	Published time.Time
}

// resolvePageID tách numeric page id từ PageURL:
//   - profile.php?id=6158... → 6158...
//   - /pages/Name/123...     → phần số cuối
//   - /Name-123...           → đuôi sau dấu "-" nếu toàn số
func (f *Facebook) resolvePageID() string {
	if f.PageID != "" {
		return f.PageID
	}
	if u, err := url.Parse(f.PageURL); err == nil {
		if id := u.Query().Get("id"); id != "" {
			return id
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if n := len(parts); n > 0 {
			seg := parts[n-1]
			if isAllDigits(seg) {
				return seg
			}
			if i := strings.LastIndex(seg, "-"); i >= 0 && isAllDigits(seg[i+1:]) {
				return seg[i+1:]
			}
		}
	}
	return ""
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (f *Facebook) fetchPosts() ([]fbPost, error) {
	if f.Token != "" {
		return f.graphPosts()
	}
	if f.Cookie != "" {
		return f.mbasicPosts()
	}
	return nil, fmtErr("FB chặn scraping nặc danh — cần facebook.access_token (Graph API) hoặc facebook.cookie (mbasic) trong config.yml")
}

// ---- Đường 1: Graph API ----

type fbGraphResp struct {
	Data []struct {
		ID           string `json:"id"`
		Message      string `json:"message"`
		PermalinkURL string `json:"permalink_url"`
		CreatedTime  string `json:"created_time"`
		FullPicture  string `json:"full_picture"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
}

const fbGraphVersion = "v21.0"

func (f *Facebook) graphPosts() ([]fbPost, error) {
	api := fmt.Sprintf("https://graph.facebook.com/%s/%s/posts?fields=id,message,permalink_url,created_time,full_picture&limit=25&access_token=%s",
		fbGraphVersion, f.resolvePageID(), url.QueryEscape(f.Token))
	req, err := newRequest("GET", api)
	if err != nil {
		return nil, err
	}
	body, code, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	posts, perr := parseGraphBody(body)
	if perr != nil {
		return nil, fmtErr("graph HTTP %d: %v", code, perr)
	}
	return posts, nil
}

func parseGraphBody(body string) ([]fbPost, error) {
	var resp fbGraphResp
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return nil, fmt.Errorf("JSON không parse được (Graph shape đổi?): %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("Graph API error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	if len(resp.Data) == 0 {
		return nil, fmt.Errorf("token hoạt động nhưng 0 bài (thiếu quyền pages_read_engagement, hoặc page chưa có bài nào)")
	}
	out := make([]fbPost, 0, len(resp.Data))
	for _, d := range resp.Data {
		p := fbPost{ID: d.ID, URL: d.PermalinkURL, Text: strings.TrimSpace(d.Message), Cover: d.FullPicture}
		if p.ID == "" || p.URL == "" {
			continue
		}
		if t, err := fbParseTime(d.CreatedTime); err == nil {
			p.Published = t
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Graph trả data nhưng không có bài hợp lệ")
	}
	return out, nil
}

// fbParseTime parse created_time của Graph API: chuẩn RFC3339 nhưng FB hay
// trả offset dạng "+0000" (thiếu dấu ":").
func fbParseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05Z0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("không parse được thời gian %q", s)
}

// ---- Đường 2: mbasic + cookie ----

// Link bài viết trên mbasic timeline: story.php?story_fbid=...&id=...
// (story_fbid có thể là số hoặc pfbid0...; HTML dùng &amp;).
var fbStoryRe = regexp.MustCompile(`href="([^"]*?story\.php\?story_fbid=([^&"']+)&(?:amp;)?id=(\d+)[^"]*)"`)

// Marker "xem đầy đủ" — nội dung bài nằm NGAY TRƯỚC anchor này; phần sau nó
// (cho tới link story kế tiếp) là UI Like/Comment + text bài kế tiếp.
var fbMoreRe = regexp.MustCompile(`(?i)(full story|toàn bộ bài viết|xem thêm)`)

// Cụm UI Like · Comment — tách text bài kế khỏi UI của bài trước.
var fbUIRe = regexp.MustCompile(`(?i)(like|thích)\s*·\s*(comment|bình luận)`)

func (f *Facebook) mbasicURL() string {
	if id := f.resolvePageID(); id != "" {
		return "https://mbasic.facebook.com/profile.php?id=" + url.QueryEscape(id) + "&v=timeline"
	}
	return strings.Replace(f.PageURL, "www.facebook.com", "mbasic.facebook.com", 1)
}

func (f *Facebook) mbasicPosts() ([]fbPost, error) {
	req, err := http.NewRequest("GET", f.mbasicURL(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Cookie", f.Cookie)
	body, code, err := doRequest(req)
	if err != nil {
		return nil, err
	}
	posts := parseMbasic(body)
	if len(posts) == 0 {
		// cookie hết hạn / login redirect → body là trang login
		if strings.Contains(body, "login") || code != 200 {
			return nil, fmtErr("mbasic HTTP %d: cookie hết hạn hoặc sai (cần c_user + xs mới)", code)
		}
		return nil, fmtErr("mbasic HTTP %d: 0 story link (markup đổi?)", code)
	}
	return posts, nil
}

func parseMbasic(raw string) []fbPost {
	matches := fbStoryRe.FindAllStringSubmatchIndex(raw, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []fbPost
	prevEnd := 0
	for _, m := range matches {
		storyID := raw[m[4]:m[5]]
		pageID := raw[m[6]:m[7]]
		postID := pageID + "_" + storyID
		if seen[postID] {
			prevEnd = m[1]
			continue
		}
		seen[postID] = true

		href := html.UnescapeString(raw[m[2]:m[3]])
		// gỡ junk params (refid, refsrc...) nhưng giữ story_fbid & id
		if u, err := url.Parse(href); err == nil {
			q := u.Query()
			keep := url.Values{}
			keep.Set("story_fbid", q.Get("story_fbid"))
			keep.Set("id", q.Get("id"))
			href = "https://www.facebook.com/permalink.php?" + keep.Encode()
		}

		// text bài viết nằm NGAY TRƯỚC anchor "Full Story": đoạn từ hết
		// link story trước đó tới đầu link này, lọc UI giữa 2 bài.
		text := fbExtractText(raw[prevEnd:m[0]])
		if len([]rune(text)) > 600 {
			text = truncateRunes(text, 600)
		}

		out = append(out, fbPost{
			ID:   postID,
			URL:  href,
			Text: text,
		})
		prevEnd = m[1]
	}
	return out
}

func fbExtractText(seg string) string {
	s := html.UnescapeString(StripTags(seg))
	s = strings.Join(strings.Fields(s), " ")
	if locs := fbMoreRe.FindAllStringIndex(s, -1); len(locs) > 0 {
		s = s[locs[len(locs)-1][1]:]
	}
	if locs := fbUIRe.FindAllStringIndex(s, -1); len(locs) > 0 {
		s = s[locs[len(locs)-1][1]:]
	}
	s = strings.TrimLeft(s, " ·•-")
	for _, mk := range []string{"Share", "Chia sẻ"} {
		s = strings.TrimPrefix(s, mk)
	}
	return strings.TrimSpace(s)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}

// title trả về tiêu đề ngắn cho card/dedup.
func (p fbPost) title() string {
	t := strings.ReplaceAll(p.Text, "\n", " ")
	if t == "" {
		return "Bài viết " + p.ID
	}
	return truncateRunes(t, 120)
}

// Fetch implements Fetcher.
func (f *Facebook) Fetch(seed bool) ([]Item, error) {
	posts, err := f.fetchPosts()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var items []Item
	for _, p := range posts {
		key := "fb:p:" + p.ID
		if f.Store.Seen(key) {
			continue
		}
		f.Store.Mark(key, now)
		if seed {
			continue
		}
		items = append(items, Item{
			Source:      "facebook",
			Kind:        KindPost,
			Title:       p.title(),
			URL:         p.URL,
			Description: p.Text,
			CoverURL:    p.Cover,
			Published:   p.Published,
		})
	}
	return items, nil
}

// ProbeUnavailable báo hiệu fetcher chưa có credential — probe SKIP thay vì
// FAIL (repo config không giữ token vì lý do bảo mật; bot thật chạy nơi khác).
func (f *Facebook) ProbeUnavailable() bool { return f.Token == "" && f.Cookie == "" }

// Probe kiểm tra fetchPosts hoạt động (credential hợp lệ, parse được bài).
func (f *Facebook) Probe() (int, error) {
	posts, err := f.fetchPosts()
	if err != nil {
		return 0, err
	}
	if len(posts) == 0 {
		return 0, fmtErr("0 bài viết (FB trả rỗng?)")
	}
	return len(posts), nil
}
