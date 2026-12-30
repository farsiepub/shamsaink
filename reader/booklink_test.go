package main

import (
	"archive/zip"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"

	blitz "shamsainkengine"
)

// Where each link of our own links book leads (e2e/books/links: a box of links set left to right in a Farsi chapter),
// found as a tap on it finds it: a paragraph's page in another chapter, one in its own, a whole chapter's start, a
// footnote the page does not draw, nowhere for the web; and a contents entry with a fragment, the same page as the link.
func TestLinks(t *testing.T) {
	fontsDir := os.Getenv("FONTS")
	if fontsDir == "" {
		t.Skip("FONTS not set")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "links.epub")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	if err := z.AddFS(os.DirFS("../e2e/books/links")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	r, err := openBook(context.Background(), file, dir, blitz.Options{Width: 1264, Height: 1680, Margin: 60, FontSize: 50, LineHeight: 1.75},
		blitz.LoadFonts(fontsDir), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	r.seek(0, 0)
	want := []struct {
		url    string
		doc    int
		later  bool // past its document's first page
		hidden bool
	}{
		{"c2.xhtml#p7", 1, true, false},
		{"#end", 0, true, false},
		{"c3.xhtml", 2, false, false},
		{"#n1", 0, false, true},
		{"https://example.org/", -1, false, false},
	}
	hits := r.book.Hits(r.page())
	if len(hits) != len(want) {
		t.Fatalf("%d links on the page, want %d: %+v", len(hits), len(want), hits)
	}
	for i, w := range want {
		h, ok := r.linkAt(hits[i].Box.Min.Add(hits[i].Box.Max).Div(2))
		if !ok || h.URL != w.url {
			t.Errorf("a tap on link %d: %q, want %q", i, h.URL, w.url)
			continue
		}
		path, id := resolveRef(r.spine[r.doc], h.URL)
		doc := r.document(path)
		if doc != w.doc {
			t.Errorf("%s: document %d, want %d", w.url, doc, w.doc)
		}
		if doc < 0 {
			continue
		}
		if got := r.hidden(doc, id); got != w.hidden {
			t.Errorf("%s: hidden %v, want %v", w.url, got, w.hidden)
		}
		if at := r.entryAt(entry{doc: doc, id: id}); at > 0 != w.later {
			t.Errorf("%s: page %d of its document, want past the first: %v", w.url, at, w.later)
		}
	}
	if _, ok := r.linkAt(image.Pt(632, 1600)); ok {
		t.Error("a tap on plain text taken by a link")
	}
	if r.hidden(1, "missing") || r.entryAt(entry{doc: 1, id: "missing"}) != 0 {
		t.Error("an id not in its document: not its start")
	}
	if d := r.document("OEBPS/c%32.xhtml"); d != 1 {
		t.Errorf("an escaped path: document %d, want 1", d)
	}
	r.relayout(blitz.Options{Width: 1264, Height: 1680, Margin: 60, FontSize: 50}) // the book's own line spacing: links lower than a finger
	r.seek(0, 0)
	b := r.book.Hits(r.page())[0].Box
	if b.Dy() >= 2*sayReach {
		t.Fatalf("the link's box %v is not lower than the reach", b)
	}
	x, y := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
	if h, ok := r.linkAt(image.Pt(x, y-sayReach+1)); !ok || h.URL != want[0].url {
		t.Errorf("a tap just above a link: %q, want %q", h.URL, want[0].url)
	}
	if h, ok := r.linkAt(image.Pt(x, y-sayReach-1)); ok {
		t.Errorf("a tap past the reach above a link taken by %q", h.URL)
	}
	toc := contents(r.pub.Manifest.TableOfContents, r.spine)
	if len(toc) != 4 || toc[2].id != "p7" || r.entryAt(toc[2]) == 0 {
		t.Errorf("the contents entry with a fragment: %+v", toc)
	}
}
