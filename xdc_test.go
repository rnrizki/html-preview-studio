package main

import (
	"strings"
	"testing"
)

// Dokumen "runtime bundle": ada elemen <x-dc> asli, tetapi bundle runtime di
// dalam <script> memuat literal "<x-dc" yang ditangkap regex lebih dulu.
func TestFixXdcNormalDocument(t *testing.T) {
	in := `<!doctype html><html><head><script>
var msg = "has no <x-dc> block";
var re = /<x-dc(?:\s[^>]*)?>/;
</script></head><body><x-dc><p>Halo</p></x-dc></body></html>`

	out := fixXdcRuntimeMarkers(in)

	if strings.Count(out, "<x-dc") != 1 {
		t.Fatalf("harus menyisakan tepat 1 elemen <x-dc>, dapat %q", out)
	}
	if !strings.Contains(out, "<x-dc><p>Halo</p></x-dc>") {
		t.Fatalf("elemen asli berubah: %q", out)
	}
	if !strings.Contains(out, `has no \x3cx-dc> block`) {
		t.Fatalf("literal di dalam script tidak di-escape: %q", out)
	}
	if !strings.Contains(out, `/\x3cx-dc(?:\s[^>]*)?>/`) {
		t.Fatalf("regex runtime tidak di-escape: %q", out)
	}
}

// Dokumen "packed": seluruh markup (termasuk <x-dc>) disimpan sebagai string di
// dalam <script type="__bundler/template">. Blok itu tidak boleh diubah, karena
// isinya di-parse sebagai JSON dan escape \x3c membuat parsing gagal.
func TestFixXdcPackedDocumentUntouched(t *testing.T) {
	in := `<html><body>
<script type="__bundler/template">
"<!DOCTYPE html>\n<html><body>\n<x-dc>\n<p>Halo</p>\n<\/x-dc>\n<script type=\"text/x-dc\" data-dc-script>class Component extends DCLogic {}</script>\n</body></html>"
</script>
<script>var unpacker = true;</script>
</body></html>`

	if out := fixXdcRuntimeMarkers(in); out != in {
		t.Fatalf("dokumen packed tidak boleh diubah, dapat %q", out)
	}
}

// Blok data non-JavaScript (JSON/HTML template) tidak boleh di-escape walaupun
// dokumennya punya elemen <x-dc> asli.
func TestFixXdcNonExecutableScriptTypes(t *testing.T) {
	in := `<html><head>
<script type="application/json">{"hint":"<x-dc> is a tag"}</script>
<script type="text/template"><x-dc>{{ body }}</x-dc></script>
<script type="module">const tag = "<x-dc>";</script>
</head><body><x-dc>isi</x-dc></body></html>`

	out := fixXdcRuntimeMarkers(in)

	if !strings.Contains(out, `{"hint":"<x-dc> is a tag"}`) {
		t.Fatalf("blok JSON berubah: %q", out)
	}
	if !strings.Contains(out, `<script type="text/template"><x-dc>{{ body }}</x-dc></script>`) {
		t.Fatalf("blok template berubah: %q", out)
	}
	if !strings.Contains(out, `const tag = "\x3cx-dc>";`) {
		t.Fatalf("script module tidak di-escape: %q", out)
	}
}

// Tanpa elemen <x-dc> sama sekali tidak ada yang perlu diperbaiki.
func TestFixXdcNoElement(t *testing.T) {
	in := `<html><body><script>var msg = "no <x-dc> here";</script></body></html>`
	if out := fixXdcRuntimeMarkers(in); out != in {
		t.Fatalf("tidak boleh berubah, dapat %q", out)
	}
}
