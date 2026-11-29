package views

import (
	"fmt"
	"strconv"
	"time"
)

type Preview struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	ClientName string `json:"client_name"`
	SubmitDate string `json:"submit_date"`
	HTMLCode   string `json:"html_code"`
	ClientNote string `json:"client_note"`
	BossReview string `json:"boss_review"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type ListPageData struct {
	Items      []Preview
	Search     string
	Page       int
	Limit      int
	Total      int
	TotalAll   int
	TotalPages int
	Host       string
	ActiveTab  string // "list" or "form"
	EditItem   *Preview
	TodayDate  string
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

func Int64ToStr(v int64) string {
	return strconv.FormatInt(v, 10)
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

