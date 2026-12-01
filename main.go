package main

import (
	"compress/gzip"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html-preview-studio/views"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed assets/*
var embeddedAssets embed.FS

var db *sql.DB

var gzipPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	// Content-Length yang di-set handler tidak valid lagi setelah dikompresi.
	g.Header().Del("Content-Length")
	return g.Writer.Write(b)
}

// compressibleRequest menentukan apakah respons boleh di-gzip. Aset biner
// (gambar, font, arsip) sudah terkompresi sehingga tidak perlu dan justru
// merusak Content-Length yang di-set handler.
func compressibleRequest(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/static/uploads/"):
		return false
	case strings.HasSuffix(p, ".png"), strings.HasSuffix(p, ".jpg"),
		strings.HasSuffix(p, ".jpeg"), strings.HasSuffix(p, ".gif"),
		strings.HasSuffix(p, ".webp"), strings.HasSuffix(p, ".avif"),
		strings.HasSuffix(p, ".ico"), strings.HasSuffix(p, ".woff"),
		strings.HasSuffix(p, ".woff2"), strings.HasSuffix(p, ".ttf"),
		strings.HasSuffix(p, ".zip"), strings.HasSuffix(p, ".gz"):
		return false
	}
	return true
}

// Middleware: Enterprise Security Headers + Gzip Compression
func withOptimizationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Enterprise Security Hardening Headers
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Vary", "Accept-Encoding")

		// 2. High-Speed Gzip Compression via sync.Pool
		// Jangan kompres aset biner (gambar/font): sudah terkompresi dan handler
		// men-set Content-Length asli, sehingga gzip membuat header tidak cocok.
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && compressibleRequest(r) {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Del("Content-Length")

			gz := gzipPool.Get().(*gzip.Writer)
			gz.Reset(w)
			defer func() {
				_ = gz.Close()
				gzipPool.Put(gz)
			}()

			gzw := &gzipResponseWriter{Writer: gz, ResponseWriter: w}
			next.ServeHTTP(gzw, r)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func initDB() {
	dataDir := filepath.Join(".", "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// 3. Tuned SQLite Pragma Parameters for High Concurrency & Low Latency
	dbPath := filepath.Join(dataDir, "previews.db")
	dsn := dbPath + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-20000)&_pragma=temp_store(MEMORY)"
	var err error
	db, err = sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatalf("Failed to open SQLite database: %v", err)
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(16)
	db.SetConnMaxLifetime(0)

	schema := `
	CREATE TABLE IF NOT EXISTS previews (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		client_name TEXT NOT NULL,
		project_tag TEXT DEFAULT '',
		submit_date TEXT NOT NULL,
		html_code TEXT NOT NULL,
		client_note TEXT DEFAULT '',
		boss_review TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_previews_title ON previews(title);
	CREATE INDEX IF NOT EXISTS idx_previews_client ON previews(client_name);
	CREATE TABLE IF NOT EXISTS uploads (
		id TEXT PRIMARY KEY,
		mime TEXT NOT NULL,
		data BLOB NOT NULL,
		size INTEGER NOT NULL,
		created_at TEXT NOT NULL
	);
	`
	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("Failed to initialize schema: %v", err)
	}

	// Idempotent migration: tambahkan kolom project_tag untuk database lama
	// (CREATE TABLE IF NOT EXISTS tidak menambah kolom pada tabel yang sudah ada).
	if _, err := db.Exec(`ALTER TABLE previews ADD COLUMN project_tag TEXT DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column name") {
			log.Printf("migration project_tag: %v", err)
		}
	}

	// Index dibuat setelah migrasi agar database lama (tanpa project_tag) tetap aman.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_previews_project_tag ON previews(project_tag)`); err != nil {
		log.Printf("index project_tag: %v", err)
	}

	// Migrasi sekali jalan: gambar base64 inline dipindah ke /static/uploads.
	migrateInlineImages()

	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM previews").Scan(&count)
	if count == 0 {
		sampleHTML := `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Goldin — Raja Emas Indonesia Digital Prototype (Go + Templ + HTMX)</title>
  <script src="https://cdn.tailwindcss.com"></script>
  <link href="https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@400;500;600;700;800&display=swap" rel="stylesheet">
  <style>
    body { font-family: 'Plus Jakarta Sans', sans-serif; background: #0f1117; color: #f3f4f6; }
    .gold-gradient { background: linear-gradient(135deg, #d4af37 0%, #f3e5ab 50%, #aa7c11 100%); }
    .gold-text { background: linear-gradient(135deg, #f5d77f 0%, #d4af37 50%, #e6ca65 100%); -webkit-background-clip: text; -webkit-text-fill-color: transparent; }
  </style>
</head>
<body class="min-h-screen flex flex-col justify-between p-6">
  <header class="max-w-4xl mx-auto w-full flex items-center justify-between border-b border-gray-800 pb-4">
    <div class="flex items-center gap-3">
      <div class="w-10 h-10 rounded-xl gold-gradient flex items-center justify-center text-black font-extrabold text-lg">RE</div>
      <div>
        <h1 class="font-bold text-lg gold-text">Goldin Prototype v1</h1>
        <p class="text-xs text-gray-400">Raja Emas Indonesia Digital Ecosystem — Go + Templ + HTMX</p>
      </div>
    </div>
    <span class="px-3 py-1 rounded-full text-xs font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/30">Hyper-Performance</span>
  </header>

  <main class="max-w-4xl mx-auto w-full my-12 text-center space-y-6">
    <div class="inline-flex items-center gap-2 px-3.5 py-1.5 rounded-full bg-gray-800/80 border border-gray-700 text-xs text-amber-300">
      ✨ Tabungan & Cicilan Emas Fisik 24K Terhubung Brankas 1:1
    </div>
    <h2 class="text-4xl sm:text-5xl font-extrabold tracking-tight leading-tight">
      Investasi Emas Murni <br><span class="gold-text">Aman, Transparan & Real-Time</span>
    </h2>
    <p class="text-gray-400 max-w-2xl mx-auto text-sm sm:text-base">
      Prototype halaman utama aplikasi Goldin yang dirender menggunakan engine Go + Templ + HTMX berkecepatan tinggi.
    </p>
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 pt-6 text-left">
      <div class="p-5 rounded-2xl bg-[#161922] border border-gray-800">
        <div class="text-xs text-gray-400">Harga Beli Emas Hari Ini</div>
        <div class="text-2xl font-bold text-amber-400 mt-1">Rp 1.425.000 <span class="text-xs text-gray-400 font-normal">/gr</span></div>
        <div class="text-xs text-emerald-400 mt-2">▲ +1.2% dari kemarin</div>
      </div>
      <div class="p-5 rounded-2xl bg-[#161922] border border-gray-800">
        <div class="text-xs text-gray-400">Harga Buyback Instan</div>
        <div class="text-2xl font-bold text-white mt-1">Rp 1.395.000 <span class="text-xs text-gray-400 font-normal">/gr</span></div>
        <div class="text-xs text-blue-400 mt-2">● Cair dalam 30 detik</div>
      </div>
      <div class="p-5 rounded-2xl bg-[#161922] border border-gray-800">
        <div class="text-xs text-gray-400">Stok Brankas Tersedia</div>
        <div class="text-2xl font-bold text-emerald-400 mt-1">100% Terjamin</div>
        <div class="text-xs text-gray-400 mt-2">Tersertifikasi SN Resmi</div>
      </div>
    </div>
  </main>

  <footer class="max-w-4xl mx-auto w-full text-center text-xs text-gray-500 border-t border-gray-800/80 pt-4">
    © 2026 PT Raja Emas Indonesia — HTML Preview Studio (Go + Templ + HTMX)
  </footer>
</body>
</html>`
		now := time.Now().Format(time.RFC3339)
		_, _ = db.Exec(`
			INSERT INTO previews (title, client_name, project_tag, submit_date, html_code, client_note, boss_review, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			"Goldin – Prototype Landing Page v1",
			"PT Goldin Indo Jaya / Raja Emas",
			"Goldin, Landing Page",
			"2026-11-29",
			sampleHTML,
			"Prototype landing page Goldin v1 dengan informasi harga beli, buyback, dan indikator brankas 24K.",
			"Tampilan sudah rapi dan sangat cepat dengan engine Go + Templ + HTMX.",
			now,
			now,
		)
	}
}

// 2. Projection Optimization: Omit large html_code column from list queries
func queryPreviews(search, tag, sort string, page, limit int) (items []views.Preview, total int, totalAll int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 15
	}
	offset := (page - 1) * limit

	_ = db.QueryRow("SELECT COUNT(*) FROM previews").Scan(&totalAll)

	var conds []string
	var args []any
	if search != "" {
		conds = append(conds, "(title LIKE ? OR client_name LIKE ? OR project_tag LIKE ? OR client_note LIKE ? OR boss_review LIKE ? OR CAST(id AS TEXT) LIKE ?)")
		like := "%" + search + "%"
		args = append(args, like, like, like, like, like, like)
	}
	if tag != "" {
		// Filter per-tag secara aman: cocokkan item tunggal di dalam daftar dipisah koma.
		conds = append(conds, "(',' || REPLACE(LOWER(project_tag), ' ', '') || ',') LIKE ?")
		args = append(args, "%,"+strings.ToLower(strings.ReplaceAll(tag, " ", ""))+",%")
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM previews %s", where)
	_ = db.QueryRow(countQuery, args...).Scan(&total)

	orderBy := "id DESC"
	switch sort {
	case "oldest":
		orderBy = "id ASC"
	case "title":
		orderBy = "LOWER(title) ASC"
	case "tag":
		orderBy = "LOWER(project_tag) ASC, id DESC"
	}

	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, limit, offset)
	rowsQuery := fmt.Sprintf(`
		SELECT id, title, client_name, project_tag, submit_date, client_note, boss_review, created_at, updated_at
		FROM previews %s
		ORDER BY %s
		LIMIT ? OFFSET ?`, where, orderBy)

	rows, err := db.Query(rowsQuery, listArgs...)
	if err != nil {
		return nil, 0, totalAll
	}
	defer rows.Close()

	for rows.Next() {
		var p views.Preview
		var tag sql.NullString
		if err := rows.Scan(&p.ID, &p.Title, &p.ClientName, &tag, &p.SubmitDate, &p.ClientNote, &p.BossReview, &p.CreatedAt, &p.UpdatedAt); err == nil {
			p.ProjectTag = tag.String
			items = append(items, p)
		}
	}
	return items, total, totalAll
}

// queryTags mengumpulkan semua tags/project unik + jumlah pemakaian untuk chip filter.
func queryTags() []views.TagCount {
	rows, err := db.Query(`SELECT project_tag FROM previews WHERE project_tag IS NOT NULL AND project_tag != ''`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	counts := map[string]int{}
	order := []string{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			continue
		}
		for _, t := range views.SplitTags(raw) {
			if _, ok := counts[t]; !ok {
				order = append(order, t)
			}
			counts[t]++
		}
	}
	out := make([]views.TagCount, 0, len(order))
	for _, t := range order {
		out = append(out, views.TagCount{Name: t, Count: counts[t]})
	}
	return out
}

func getPreviewByID(id int64) (*views.Preview, error) {
	var p views.Preview
	var tag sql.NullString
	err := db.QueryRow(`
		SELECT id, title, client_name, project_tag, submit_date, html_code, client_note, boss_review, created_at, updated_at
		FROM previews WHERE id = ?`, id).Scan(
		&p.ID, &p.Title, &p.ClientName, &tag, &p.SubmitDate, &p.HTMLCode, &p.ClientNote, &p.BossReview, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.ProjectTag = tag.String
	return &p, nil
}

// getPreviewMetaByID mengambil metadata preview TANPA kolom html_code.
// Dipakai form edit agar respons tetap kecil: html_code bisa berisi gambar
// base64 berukuran puluhan MB dan itu penyebab utama klik "edit" terasa lambat.
func getPreviewMetaByID(id int64) (*views.Preview, int64, error) {
	var p views.Preview
	var tag sql.NullString
	var size int64
	err := db.QueryRow(`
		SELECT id, title, client_name, project_tag, submit_date, client_note, boss_review, created_at, updated_at,
		       COALESCE(LENGTH(html_code), 0)
		FROM previews WHERE id = ?`, id).Scan(
		&p.ID, &p.Title, &p.ClientName, &tag, &p.SubmitDate, &p.ClientNote, &p.BossReview, &p.CreatedAt, &p.UpdatedAt, &size,
	)
	if err != nil {
		return nil, 0, err
	}
	p.ProjectTag = tag.String
	return &p, size, nil
}

// getHTMLCodeByID hanya mengambil kolom html_code (untuk lazy-load di form edit).
func getHTMLCodeByID(id int64) (string, error) {
	var code sql.NullString
	err := db.QueryRow(`SELECT html_code FROM previews WHERE id = ?`, id).Scan(&code)
	return code.String, err
}

// dataURIPattern mencocokkan gambar inline base64 di dalam kode HTML.
var dataURIPattern = regexp.MustCompile(`data:(image/[a-zA-Z0-9.+-]+);base64,([A-Za-z0-9+/=]+)`)

// externalizeDataURIs memindahkan gambar base64 inline ke tabel uploads lalu
// mengganti src-nya menjadi /static/uploads/<id>. Ini mengecilkan html_code
// secara drastis sehingga list, render, dan form edit jadi ringan.
func externalizeDataURIs(htmlCode string) (string, int) {
	if !strings.Contains(htmlCode, "data:image") {
		return htmlCode, 0
	}
	extracted := 0
	out := dataURIPattern.ReplaceAllStringFunc(htmlCode, func(match string) string {
		sub := dataURIPattern.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		mime := strings.ToLower(sub[1])
		raw, err := base64.StdEncoding.DecodeString(sub[2])
		if err != nil {
			// Coba varian tanpa padding (sebagian generator membuang '=').
			raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(sub[2], "="))
			if err != nil {
				return match
			}
		}
		// Batas aman: lewati file absurd (>16MB) agar tidak memblokir request.
		if len(raw) == 0 || len(raw) > 16<<20 {
			return match
		}
		id, err := newUploadID()
		if err != nil {
			return match
		}
		if _, err := db.Exec(`INSERT OR IGNORE INTO uploads (id, mime, data, size, created_at) VALUES (?, ?, ?, ?, ?)`,
			id, mime, raw, len(raw), time.Now().Format(time.RFC3339)); err != nil {
			return match
		}
		extracted++
		return "/static/uploads/" + id
	})
	return out, extracted
}

func newUploadID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// xdcTagLiteralPattern mencari literal "<x-dc" yang bukan elemen asli.
var xdcTagLiteralPattern = regexp.MustCompile(`<x-dc`)

// realXdcElementPattern mencari elemen komponen sebenarnya.
var realXdcElementPattern = regexp.MustCompile(`<x-dc(?:\s[^<>]*)?>`)

// scriptElementPattern mencocokkan satu elemen <script> lengkap dengan isinya.
// Group 1 berisi atribut-atribut pada tag pembuka.
var scriptElementPattern = regexp.MustCompile(`(?is)<script\b([^>]*)>.*?</script>`)

// scriptTypePattern mengambil nilai atribut type pada tag pembuka <script>.
var scriptTypePattern = regexp.MustCompile(`(?i)\btype\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)

// executableScriptType melaporkan apakah isi blok <script> dijalankan browser
// sebagai JavaScript. Hanya blok seperti inilah yang aman di-escape: blok data
// seperti type="__bundler/template" atau type="text/x-dc" berisi markup/JSON
// literal yang akan rusak bila ditambahi escape \x3c.
func executableScriptType(attrs string) bool {
	m := scriptTypePattern.FindStringSubmatch(attrs)
	if m == nil {
		// Tanpa atribut type, browser mengeksekusi isinya sebagai JavaScript.
		return true
	}
	value := m[1] + m[2] + m[3]
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "module", "text/javascript", "application/javascript",
		"text/ecmascript", "application/ecmascript":
		return true
	}
	return false
}

// hasRealXdcElement melaporkan apakah dokumen punya elemen <x-dc> di luar blok
// <script>. Dokumen "packed" menyimpan seluruh markup di dalam script bundler,
// sehingga elemen di dalam script bukan elemen yang dirender browser.
func hasRealXdcElement(htmlCode string) bool {
	return realXdcElementPattern.MatchString(scriptElementPattern.ReplaceAllString(htmlCode, ""))
}

// fixXdcRuntimeMarkers mengatasi bug template design-tool: runtime-nya mencari
// komponen dengan regex /<x-dc(?:\s[^>]*)?>/ atas teks dokumen. Bila di dalam
// <script> ada string seperti "has no <x-dc> block", regex itu menemukan teks
// JS tersebut lebih dulu daripada elemen <x-dc> asli, sehingga template yang
// diekstrak jadi potongan JS dan halaman tampil kosong saat disajikan via HTTP.
// Literal tersebut di-escape menjadi \x3cx-dc agar tidak ikut cocok, tanpa
// mengubah perilaku JavaScript-nya (\x3c adalah karakter '<').
func fixXdcRuntimeMarkers(htmlCode string) string {
	if !strings.Contains(htmlCode, "<x-dc") {
		return htmlCode
	}
	// Bila tidak ada elemen asli di luar script, dokumen ini "packed" dan tidak
	// melewati jalur fetch() runtime, jadi tidak boleh diubah sama sekali.
	if !hasRealXdcElement(htmlCode) {
		return htmlCode
	}
	return scriptElementPattern.ReplaceAllStringFunc(htmlCode, func(block string) string {
		if !strings.Contains(block, "<x-dc") {
			return block
		}
		sub := scriptElementPattern.FindStringSubmatch(block)
		if len(sub) < 2 || !executableScriptType(sub[1]) {
			return block
		}
		open := strings.Index(block, ">")
		if open < 0 {
			return block
		}
		head, body := block[:open+1], block[open+1:]
		return head + xdcTagLiteralPattern.ReplaceAllString(body, `\x3cx-dc`)
	})
}

// migrateInlineImages mengubah data lama: gambar base64 inline dipindah ke tabel
// uploads sekali saja saat startup. Idempotent karena setelah diproses tidak ada
// lagi pola data:image/...;base64 di html_code.
func migrateInlineImages() {
	rows, err := db.Query(`SELECT id, html_code FROM previews WHERE html_code LIKE '%data:image%base64%'`)
	if err != nil {
		return
	}
	type pending struct {
		id   int64
		code string
	}
	var items []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.code); err == nil {
			items = append(items, p)
		}
	}
	rows.Close()
	for _, it := range items {
		newCode, n := externalizeDataURIs(it.code)
		if n == 0 {
			continue
		}
		before, after := len(it.code), len(newCode)
		if _, err := db.Exec(`UPDATE previews SET html_code = ?, updated_at = ? WHERE id = ?`,
			newCode, time.Now().Format(time.RFC3339), it.id); err != nil {
			log.Printf("migrasi gambar inline #%d: %v", it.id, err)
			continue
		}
		log.Printf("migrasi gambar inline #%d: %d gambar dipindah ke /static/uploads (%d -> %d bytes)", it.id, n, before, after)
	}
}

func buildPageData(r *http.Request, activeTab string, editItem *views.Preview) views.ListPageData {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	tagFilter := strings.TrimSpace(r.URL.Query().Get("tag"))
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = "newest"
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit := 15
	items, total, totalAll := queryPreviews(search, tagFilter, sort, page, limit)
	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	if totalPages < 1 {
		totalPages = 1
	}
	host := r.Host
	if host == "" {
		host = "htmlx.rajaemas.cloud"
	}
	return views.ListPageData{
		Items:      items,
		Tags:       queryTags(),
		Search:     search,
		TagFilter:  tagFilter,
		Sort:       sort,
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalAll:   totalAll,
		TotalPages: totalPages,
		Host:       host,
		ActiveTab:  activeTab,
		EditItem:   editItem,
		TodayDate:  time.Now().Format("2006-01-02"),
	}
}

func main() {
	initDB()

	mux := http.NewServeMux()

	// 4. Embedded Static Assets with Immutable 1-Year Cache & ETag
	assetsSubFS, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		log.Fatalf("Failed to mount embedded assets: %v", err)
	}
	staticServer := http.FileServer(http.FS(assetsSubFS))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", `"v2-go-templ-htmx"`)
		if r.Header.Get("If-None-Match") == `"v2-go-templ-htmx"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		http.StripPrefix("/static/", staticServer).ServeHTTP(w, r)
	})

	// Root full page
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data := buildPageData(r, "list", nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.Page(data).Render(r.Context(), w)
	})

	// HTMX Partial: Switch to List View
	mux.HandleFunc("/htmx/list", func(w http.ResponseWriter, r *http.Request) {
		data := buildPageData(r, "list", nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.AppContent(data).Render(r.Context(), w)
	})

	// HTMX Partial: Table + Pagination only
	mux.HandleFunc("/htmx/table", func(w http.ResponseWriter, r *http.Request) {
		data := buildPageData(r, "list", nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.TableResponse(data).Render(r.Context(), w)
	})

	// HTMX Partial: Switch to Create or Edit Form View
	mux.HandleFunc("/htmx/form", func(w http.ResponseWriter, r *http.Request) {
		var editItem *views.Preview
		var htmlSize int64
		if idStr := r.URL.Query().Get("id"); idStr != "" {
			if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
				// Metadata saja (tanpa html_code) supaya respons form tetap kecil.
				editItem, htmlSize, _ = getPreviewMetaByID(id)
			}
		}
		data := buildPageData(r, "form", editItem)
		data.HTMLCodeSize = htmlSize
		data.HasHTMLCode = htmlSize > 0
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.AppContent(data).Render(r.Context(), w)
	})

	// HTMX Partial: Lazy-load kode HTML ke textarea form edit
	mux.HandleFunc("/htmx/code", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("id")), 10, 64)
		if err != nil {
			http.Error(w, "Invalid ID", http.StatusBadRequest)
			return
		}
		code, err := getHTMLCodeByID(id)
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = views.CodeTextarea(code).Render(r.Context(), w)
	})

	// HTMX Partial: Open Preview Modal
	mux.HandleFunc("/htmx/modal/", func(w http.ResponseWriter, r *http.Request) {
		idStr := strings.TrimPrefix(r.URL.Path, "/htmx/modal/")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, "Invalid ID", http.StatusBadRequest)
			return
		}
		item, err := getPreviewByID(id)
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.PreviewModal(*item).Render(r.Context(), w)
	})

	// HTMX Form Submit (Create or Update)
	mux.HandleFunc("/htmx/previews", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		idStr := strings.TrimSpace(r.FormValue("id"))
		title := strings.TrimSpace(r.FormValue("title"))
		clientName := strings.TrimSpace(r.FormValue("client_name"))
		projectTag := strings.TrimSpace(r.FormValue("project_tag"))
		submitDate := strings.TrimSpace(r.FormValue("submit_date"))
		htmlCode := r.FormValue("html_code")
		clientNote := strings.TrimSpace(r.FormValue("client_note"))
		bossReview := strings.TrimSpace(r.FormValue("boss_review"))
		// Ditandai "1" oleh form edit saat kode belum dimuat (lazy-load).
		codeUntouched := r.FormValue("code_untouched") == "1"

		now := time.Now().Format(time.RFC3339)

		// Gambar base64 inline dipindah ke /static/uploads supaya html_code tetap kecil.
		htmlCode, _ = externalizeDataURIs(htmlCode)

		if idStr != "" {
			if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
				if codeUntouched {
					// Kode tidak dimuat di form: pertahankan html_code lama apa adanya.
					_, _ = db.Exec(`
						UPDATE previews
						SET title = ?, client_name = ?, project_tag = ?, submit_date = ?, client_note = ?, boss_review = ?, updated_at = ?
						WHERE id = ?`,
						title, clientName, projectTag, submitDate, clientNote, bossReview, now, id,
					)
				} else {
					_, _ = db.Exec(`
						UPDATE previews
						SET title = ?, client_name = ?, project_tag = ?, submit_date = ?, html_code = ?, client_note = ?, boss_review = ?, updated_at = ?
						WHERE id = ?`,
						title, clientName, projectTag, submitDate, htmlCode, clientNote, bossReview, now, id,
					)
				}
			}
		} else if title != "" && clientName != "" && htmlCode != "" {
			_, _ = db.Exec(`
				INSERT INTO previews (title, client_name, project_tag, submit_date, html_code, client_note, boss_review, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				title, clientName, projectTag, submitDate, htmlCode, clientNote, bossReview, now, now,
			)
		}

		data := buildPageData(r, "list", nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.AppContent(data).Render(r.Context(), w)
	})

	// HTMX Delete Preview
	mux.HandleFunc("/htmx/previews/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		idStr := strings.TrimPrefix(r.URL.Path, "/htmx/previews/")
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			_, _ = db.Exec("DELETE FROM previews WHERE id = ?", id)
		}
		data := buildPageData(r, "list", nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = views.AppContent(data).Render(r.Context(), w)
	})

	// Gambar hasil ekstraksi base64 (disimpan di tabel uploads)
	mux.HandleFunc("/static/uploads/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/static/uploads/")
		if id == "" || strings.ContainsAny(id, "/\\.") {
			http.NotFound(w, r)
			return
		}
		var mime string
		var data []byte
		if err := db.QueryRow(`SELECT mime, data FROM uploads WHERE id = ?`, id).Scan(&mime, &data); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	})

	// Raw HTML Render Endpoint
	mux.HandleFunc("/render/", func(w http.ResponseWriter, r *http.Request) {
		idStr := strings.TrimPrefix(r.URL.Path, "/render/")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		item, err := getPreviewByID(id)
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body style='font-family:sans-serif;padding:2rem;'><h2>404 - Prototype HTML tidak ditemukan</h2></body></html>"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(fixXdcRuntimeMarkers(item.HTMLCode)))
	})

	// JSON Healthcheck API
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		var count int
		err := db.QueryRow("SELECT COUNT(*) FROM previews").Scan(&count)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "ok",
			"engine":     "Hyper-Performance v2 (Go + Templ + HTMX + Gzip + Embedded Assets)",
			"dbActive":   err == nil,
			"totalItems": count,
			"host":       r.Host,
		})
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	log.Printf("HTML Preview Studio v2 (Go + Templ + HTMX) listening on 0.0.0.0:%s", port)
	if err := http.ListenAndServe("0.0.0.0:"+port, withOptimizationMiddleware(mux)); err != nil {
		log.Fatal(err)
	}
}
