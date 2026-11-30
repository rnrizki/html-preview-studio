package views

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Preview struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	ClientName string `json:"client_name"`
	SubmitDate string `json:"submit_date"`
	ProjectTag string `json:"project_tag"`
	HTMLCode   string `json:"html_code"`
	ClientNote string `json:"client_note"`
	BossReview string `json:"boss_review"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// TagCount dipakai untuk chip filter tags/project di frontend.
type TagCount struct {
	Name  string
	Count int
}

type ListPageData struct {
	Items      []Preview
	Tags       []TagCount
	Search     string
	TagFilter  string
	Sort       string
	Page       int
	Limit      int
	Total      int
	TotalAll   int
	TotalPages int
	Host       string
	ActiveTab  string // "list" or "form"
	EditItem   *Preview
	TodayDate  string
	// Lazy-load metadata kode HTML: form edit tidak lagi mengirim seluruh html_code
	// (bisa berisi gambar base64 puluhan MB). Kode dimuat terpisah via HTMX.
	HTMLCodeSize int64
	HasHTMLCode  bool
}

func FormatIndoDate(isoStr string) string {
	if isoStr == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, isoStr)
	if err != nil {
		return isoStr
	}
	months := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	m := months[int(t.Month())-1]
	return fmt.Sprintf("%02d %s %d, %02d.%02d", t.Day(), m, t.Year(), t.Hour(), t.Minute())
}

func IntToStr(v int) string {
	return strconv.Itoa(v)
}

// HumanSize menampilkan ukuran byte dalam bentuk ringkas (KB/MB).
func HumanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func Int64ToStr(v int64) string {
	return strconv.FormatInt(v, 10)
}

// SplitTags memecah string tags/project (dipisah koma) jadi list tag pendek.
func SplitTags(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

// TagURL menghasilkan URL HTMX tabel dengan filter tag tertentu (klik chip = urutkan/kelompokkan).
func TagURL(search, tag, sort string, page int) string {
	if page < 1 {
		page = 1
	}
	v := url.Values{}
	v.Set("tag", tag)
	if search != "" {
		v.Set("search", search)
	}
	if sort != "" && sort != "newest" {
		v.Set("sort", sort)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return "/htmx/table?" + v.Encode()
}

// TableURL menghasilkan URL HTMX tabel lengkap (search + tag + sort + page).
func TableURL(search, tag, sort string, page int) string {
	if page < 1 {
		page = 1
	}
	v := url.Values{}
	if search != "" {
		v.Set("search", search)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if sort != "" && sort != "newest" {
		v.Set("sort", sort)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	q := v.Encode()
	if q == "" {
		return "/htmx/table"
	}
	return "/htmx/table?" + q
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func editVal(item *Preview, field, fallback string) string {
	if item == nil {
		return fallback
	}
	switch field {
	case "title":
		return item.Title
	case "submit_date":
		return item.SubmitDate
	case "client_name":
		return item.ClientName
	case "project_tag":
		return item.ProjectTag
	case "html_code":
		return item.HTMLCode
	case "client_note":
		return item.ClientNote
	case "boss_review":
		return item.BossReview
	default:
		return fallback
	}
}