const express = require('express');
const path = require('path');
const fs = require('fs');
const Database = require('better-sqlite3');

const app = express();
const PORT = process.env.PORT || 3000;

// Ensure data directory exists
const dataDir = path.join(__dirname, 'data');
if (!fs.existsSync(dataDir)) {
  fs.mkdirSync(dataDir, { recursive: true });
}

// Initialize SQLite database
const dbPath = path.join(dataDir, 'previews.db');
const db = new Database(dbPath);
db.pragma('journal_mode = WAL');

db.exec(`
  CREATE TABLE IF NOT EXISTS previews (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    client_name TEXT NOT NULL,
    submit_date TEXT NOT NULL,
    html_code TEXT NOT NULL,
    client_note TEXT DEFAULT '',
    boss_review TEXT DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
  )
`);

// Seed initial sample if table is completely empty
const countRow = db.prepare('SELECT COUNT(*) as total FROM previews').get();
if (countRow.total === 0) {
  const sampleGoldinHtml = `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Goldin — Raja Emas Indonesia Digital Prototype</title>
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
        <p class="text-xs text-gray-400">Raja Emas Indonesia Digital Ecosystem</p>
      </div>
    </div>
    <span class="px-3 py-1 rounded-full text-xs font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/30">Live Prototype</span>
  </header>

  <main class="max-w-4xl mx-auto w-full my-12 text-center space-y-6">
    <div class="inline-flex items-center gap-2 px-3.5 py-1.5 rounded-full bg-gray-800/80 border border-gray-700 text-xs text-amber-300">
      ✨ Tabungan & Cicilan Emas Fisik 24K Terhubung Brankas 1:1
    </div>
    <h2 class="text-4xl sm:text-5xl font-extrabold tracking-tight leading-tight">
      Investasi Emas Murni <br><span class="gold-text">Aman, Transparan & Real-Time</span>
    </h2>
    <p class="text-gray-400 max-w-2xl mx-auto text-sm sm:text-base">
      Prototype halaman utama aplikasi Goldin untuk peninjauan desain UI/UX, simulasi buyback instan, dan pengecekan nomor seri (SN) emas fisik.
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
    © 2026 PT Raja Emas Indonesia — HTML Preview Studio
  </footer>
</body>
</html>`;

  const now = new Date().toISOString();
  db.prepare(`
    INSERT INTO previews (title, client_name, submit_date, html_code, client_note, boss_review, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?)
  `).run(
    'Goldin – Prototype Landing Page v1',
    'PT Goldin Indo Jaya / Raja Emas',
    '2026-11-29',
    sampleGoldinHtml,
    'Prototype landing page Goldin v1 dengan informasi harga beli, buyback, dan indikator brankas 24K.',
    'Tampilan sudah rapi dan responsif, lanjutkan ke tahap integrasi API.',
    now,
    now
  );
}

app.use(express.json({ limit: '50mb' }));
app.use(express.urlencoded({ extended: true, limit: '50mb' }));
app.use(express.static(path.join(__dirname, 'public')));

// Healthcheck & DB status
app.get('/api/health', (req, res) => {
  try {
    const row = db.prepare('SELECT COUNT(*) as count FROM previews').get();
    res.json({
      status: 'ok',
      dbActive: true,
      totalItems: row.count,
      host: req.hostname || 'html.rajaemas.cloud'
    });
  } catch (err) {
    res.status(500).json({ status: 'error', dbActive: false, error: err.message });
  }
});

// List previews with search and pagination (15 per page)
app.get('/api/previews', (req, res) => {
  try {
    const search = (req.query.search || '').trim();
    const page = Math.max(1, parseInt(req.query.page || '1', 10));
    const limit = Math.min(50, Math.max(1, parseInt(req.query.limit || '15', 10)));
    const offset = (page - 1) * limit;

    let whereClause = '';
    let params = [];

    if (search) {
      whereClause = `WHERE title LIKE ? OR client_name LIKE ? OR client_note LIKE ? OR boss_review LIKE ? OR CAST(id AS TEXT) LIKE ?`;
      const likeTerm = `%${search}%`;
      params = [likeTerm, likeTerm, likeTerm, likeTerm, likeTerm];
    }

    const totalRow = db.prepare(`SELECT COUNT(*) as total FROM previews ${whereClause}`).get(...params);
    const totalAllRow = db.prepare(`SELECT COUNT(*) as total FROM previews`).get();

    const rows = db.prepare(`
      SELECT id, title, client_name, submit_date, html_code, client_note, boss_review, created_at, updated_at
      FROM previews
      ${whereClause}
      ORDER BY id DESC
      LIMIT ? OFFSET ?
    `).all(...params, limit, offset);

    res.json({
      success: true,
      data: rows,
      pagination: {
        page,
        limit,
        total: totalRow.total,
        totalAll: totalAllRow.total,
        totalPages: Math.max(1, Math.ceil(totalRow.total / limit))
      }
    });
  } catch (err) {
    res.status(500).json({ success: false, error: err.message });
  }
});

// Get single preview
app.get('/api/previews/:id', (req, res) => {
  try {
    const row = db.prepare('SELECT * FROM previews WHERE id = ?').get(req.params.id);
    if (!row) {
      return res.status(404).json({ success: false, error: 'Preview tidak ditemukan' });
    }
    res.json({ success: true, data: row });
  } catch (err) {
    res.status(500).json({ success: false, error: err.message });
  }
});

// Create new preview
app.post('/api/previews', (req, res) => {
  try {
    const { title, client_name, submit_date, html_code, client_note, boss_review } = req.body;
    if (!title || !client_name || !submit_date || !html_code) {
      return res.status(400).json({
        success: false,
        error: 'Judul Prototype, Tanggal Submit, Nama Uploader, dan Kode HTML wajib diisi.'
      });
    }

    const now = new Date().toISOString();
    const result = db.prepare(`
      INSERT INTO previews (title, client_name, submit_date, html_code, client_note, boss_review, created_at, updated_at)
      VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    `).run(
      title.trim(),
      client_name.trim(),
      submit_date.trim(),
      html_code,
      (client_note || '').trim(),
      (boss_review || '').trim(),
      now,
      now
    );

    const created = db.prepare('SELECT * FROM previews WHERE id = ?').get(result.lastInsertRowid);
    res.status(201).json({ success: true, data: created });
  } catch (err) {
    res.status(500).json({ success: false, error: err.message });
  }
});

// Update existing preview
app.put('/api/previews/:id', (req, res) => {
  try {
    const existing = db.prepare('SELECT * FROM previews WHERE id = ?').get(req.params.id);
    if (!existing) {
      return res.status(404).json({ success: false, error: 'Preview tidak ditemukan' });
    }

    const title = req.body.title !== undefined ? req.body.title.trim() : existing.title;
    const client_name = req.body.client_name !== undefined ? req.body.client_name.trim() : existing.client_name;
    const submit_date = req.body.submit_date !== undefined ? req.body.submit_date.trim() : existing.submit_date;
    const html_code = req.body.html_code !== undefined ? req.body.html_code : existing.html_code;
    const client_note = req.body.client_note !== undefined ? req.body.client_note.trim() : existing.client_note;
    const boss_review = req.body.boss_review !== undefined ? req.body.boss_review.trim() : existing.boss_review;

    if (!title || !client_name || !submit_date || !html_code) {
      return res.status(400).json({
        success: false,
        error: 'Judul Prototype, Tanggal Submit, Nama Uploader, dan Kode HTML wajib diisi.'
      });
    }

    const now = new Date().toISOString();
    db.prepare(`
      UPDATE previews
      SET title = ?, client_name = ?, submit_date = ?, html_code = ?, client_note = ?, boss_review = ?, updated_at = ?
      WHERE id = ?
    `).run(title, client_name, submit_date, html_code, client_note, boss_review, now, req.params.id);

    const updated = db.prepare('SELECT * FROM previews WHERE id = ?').get(req.params.id);
    res.json({ success: true, data: updated });
  } catch (err) {
    res.status(500).json({ success: false, error: err.message });
  }
});

// Delete preview
app.delete('/api/previews/:id', (req, res) => {
  try {
    const existing = db.prepare('SELECT id FROM previews WHERE id = ?').get(req.params.id);
    if (!existing) {
      return res.status(404).json({ success: false, error: 'Preview tidak ditemukan' });
    }
    db.prepare('DELETE FROM previews WHERE id = ?').run(req.params.id);
    res.json({ success: true });
  } catch (err) {
    res.status(500).json({ success: false, error: err.message });
  }
});

// Raw standalone HTML render endpoint (for new tab or iframe)
app.get('/render/:id', (req, res) => {
  try {
    const row = db.prepare('SELECT html_code, title FROM previews WHERE id = ?').get(req.params.id);
    if (!row) {
      return res.status(404).send('<!DOCTYPE html><html><body style="font-family:sans-serif;padding:2rem;"><h2>404 - Prototype HTML tidak ditemukan</h2></body></html>');
    }
    res.setHeader('Content-Type', 'text/html; charset=utf-8');
    res.send(row.html_code);
  } catch (err) {
    res.status(500).send('Error rendering HTML: ' + err.message);
  }
});

// Fallback to index.html
app.get('*', (req, res) => {
  res.sendFile(path.join(__dirname, 'public', 'index.html'));
});

app.listen(PORT, '0.0.0.0', () => {
  console.log(`HTML Preview Studio running on http://0.0.0.0:${PORT}`);
});
