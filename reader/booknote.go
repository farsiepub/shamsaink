package main

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"image"
	"net/url"
	"slices"
	"strings"

	"shamsainkreader/device"
	"shamsainkreader/ui"

	blitz "shamsainkengine"

	xhtml "golang.org/x/net/html"
)

// Notes in place (2026-12-09, the maintainer: lesson 1's answers are note links, and a tap on one turned the page): a
// note link (epub:type noteref) tapped shows its note in a card hung by the link (ui.DrawNote, templates/note.html),
// in the highlight menu's place (s.mn, no words chosen): a tap off it closes it, a hold does nothing, the page never
// turns. The note is read from its document as the book has it, cleaned to its text and simple inline marks.

// Links in the text (2026-12-29, the maintainer: a tap on one turned the page): any other link within the book goes to its
// target as a contents entry does (jump), the way back the dock's "Back to page N"; one to a footnote the page does not
// draw (an aside marked footnote) shows it in the card as a note link does, or it could not be read at all. A link out
// of the book, or to a file that is not one of its pages, is text: a tap on it turns the page.

// linked follows the link under a tap on the page shown, if there is one to follow (true). A note link whose note is not
// found takes the tap too, so a tap meant for it never turns the page.
func (s *session) linked(g device.Gesture) bool {
	r := s.r
	h, ok := r.linkAt(image.Pt(g.X, g.Y))
	if !ok {
		return false
	}
	path, id := resolveRef(r.spine[r.doc], h.URL)
	if slices.Contains(strings.Fields(h.Role), "noteref") {
		note, ok := r.readNote(path, id)
		if !ok {
			fmt.Printf("note: %s not found\n", h.URL)
			return true
		}
		s.showNote(note, id, h.Box)
		return true
	}
	doc := r.document(path)
	if doc < 0 {
		return false
	}
	if r.hidden(doc, id) {
		if note, ok := r.readNote(path, id); ok {
			s.showNote(note, id, h.Box)
			return true
		}
	}
	at := r.entryAt(entry{doc: doc, id: id})
	fmt.Printf("link: %s\n", h.URL)
	if doc != r.doc || at != r.at { // on the page shown already: nowhere to go, the way back kept
		s.jump(doc, at)
	}
	return true
}

// linkAt is the link under a tap at p on the page shown (its box grown to the reach; of two, the nearer).
func (r *reading) linkAt(p image.Point) (link blitz.Hit, ok bool) {
	dist := -1
	for _, h := range r.book.Hits(r.page()) {
		if h.Kind != "link" || !p.In(reach(h.Box)) {
			continue
		}
		if d := away(p, h.Box); dist < 0 || d < dist {
			link, ok, dist = h, true, d
		}
	}
	return link, ok
}

// document is the spine document at path (as resolve gives it), however either is escaped; -1 for none.
func (r *reading) document(path string) int {
	plain := func(s string) string {
		if u, err := url.PathUnescape(s); err == nil {
			return u
		}
		return s
	}
	if path == "" {
		return -1
	}
	return slices.IndexFunc(r.spine, func(s string) bool { return plain(s) == plain(path) })
}

// hidden says whether the element id of document doc is in a footnote the engine does not draw (lib.rs's style: an
// aside marked footnote). The document is read for it only when the engine has no box for the element.
func (r *reading) hidden(doc int, id string) bool {
	if id == "" {
		return false
	}
	r.book.Layout(doc)
	if page, boxes := r.book.Find(doc, id); page < 0 || len(boxes) > 0 {
		return false
	}
	for n := r.element(r.spine[doc], id); n != nil; n = n.Parent {
		if n.Data == "aside" && slices.Contains(strings.Fields(strings.ToLower(attr(n, "epub:type"))), "footnote") {
			return true
		}
	}
	return false
}

// showNote shows a note in its card, hung by its link's box.
func (s *session) showNote(note ui.Note, id string, link image.Rectangle) {
	s.mn, s.sel = ui.DrawNote(note, s.rd.fonts, s.scr.W, s.scr.H/2), nil
	s.mn.Hang(link, 0, s.scr.H)
	s.mn.Centre(link, s.scr.W)
	s.refresh(s.mn.Rect(), device.WfREAGL)
	at := s.mn.Rect()
	fmt.Printf("note: %s shown at %d,%d\n", id, at.Min.X, at.Min.Y)
}

// resolveRef is a link's target, as a page's document has it, as a path in the book and a fragment: against the
// document's own path; "" for a target outside the book.
func resolveRef(doc, ref string) (path, id string) {
	u, err := url.Parse(ref)
	if err != nil {
		return "", ""
	}
	if path = resolve(doc, ref); path == "" {
		return "", ""
	}
	return path, u.Fragment
}

// element is the element id of the document at path (a path in the book); nil for none.
func (r *reading) element(path, id string) *xhtml.Node {
	if path == "" || id == "" {
		return nil
	}
	data, err := r.read(path)
	if err != nil {
		return nil
	}
	doc, err := xhtml.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return byID(doc, id)
}

// readNote reads the element id of the document at path (a path in the book) as a note: its content cleaned, its
// language and direction its own or its ancestors' (the document's).
func (r *reading) readNote(path, id string) (ui.Note, bool) {
	n := r.element(path, id)
	if n == nil {
		return ui.Note{}, false
	}
	note := ui.Note{}
	for a := n; a != nil; a = a.Parent {
		if note.Lang == "" {
			note.Lang = cmpOr(attr(a, "lang"), attr(a, "xml:lang"))
		}
		if note.Dir == "" {
			note.Dir = attr(a, "dir")
		}
	}
	var b strings.Builder
	cleanNote(&b, n, true)
	out := strings.TrimSpace(b.String())
	if out == "" {
		return ui.Note{}, false
	}
	if !strings.HasPrefix(out, "<p") { // text straight in the note: a paragraph of its own
		out = "<p>" + out + "</p>"
	}
	note.HTML = template.HTML(out)
	return note, true
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// byID is the element with this id under n (nil for none).
func byID(n *xhtml.Node, id string) *xhtml.Node {
	if n.Type == xhtml.ElementNode && attr(n, "id") == id {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := byID(c, id); f != nil {
			return f
		}
	}
	return nil
}

// attr is n's attribute key ("" for none; a prefixed one, xml:lang, by its whole name).
func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		name := a.Key
		if a.Namespace != "" {
			name = a.Namespace + ":" + a.Key
		}
		if name == key {
			return a.Val
		}
	}
	return ""
}

// noteInline are the inline elements a note keeps (with their lang and dir): text marks, nothing that acts or shows a
// picture. noteBlock are the blocks it keeps as paragraphs.
var (
	noteInline = []string{"i", "em", "b", "strong", "span", "bdi", "sub", "sup", "small", "br", "ruby", "rt", "rp", "q", "cite", "code", "abbr"}
	noteBlock  = []string{"p", "div", "li", "blockquote", "dd", "dt", "h1", "h2", "h3", "h4", "h5", "h6"}
)

// cleanNote writes n's content (n itself too, unless top) as the card shows it: text escaped; the inline marks of
// noteInline with their lang and dir; the blocks of noteBlock as paragraphs; a link within the book (back to the page,
// as a lesson's "Back") left out whole, a link out of it as its text; anything else (a picture, a script, a form) left
// out, the text in it kept unless it is a script or a style.
func cleanNote(b *strings.Builder, n *xhtml.Node, top bool) {
	switch n.Type {
	case xhtml.TextNode:
		b.WriteString(html.EscapeString(n.Data))
		return
	case xhtml.ElementNode:
	default:
		return
	}
	tag := n.Data
	if !top {
		switch {
		case tag == "script" || tag == "style" || tag == "img" || tag == "svg" || tag == "audio" || tag == "video":
			return
		case tag == "a":
			if u, err := url.Parse(attr(n, "href")); err == nil && u.Scheme == "" && u.Host == "" {
				return // within the book: back to the page, which the card is
			}
		case slices.Contains(noteInline, tag):
			b.WriteString("<" + tag + langDir(n) + ">")
			if tag == "br" {
				return
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				cleanNote(b, c, false)
			}
			b.WriteString("</" + tag + ">")
			return
		case slices.Contains(noteBlock, tag) && !hasBlock(n):
			b.WriteString("<p" + langDir(n) + ">")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				cleanNote(b, c, false)
			}
			b.WriteString("</p>")
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		cleanNote(b, c, false)
	}
}

// hasBlock says whether a block of noteBlock is under n (then n is unwrapped, its blocks the paragraphs).
func hasBlock(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && (slices.Contains(noteBlock, c.Data) || hasBlock(c)) {
			return true
		}
	}
	return false
}

// langDir is n's lang and dir as attributes, escaped ("" for none).
func langDir(n *xhtml.Node) string {
	out := ""
	if l := cmpOr(attr(n, "lang"), attr(n, "xml:lang")); l != "" {
		out += ` lang="` + html.EscapeString(l) + `"`
	}
	if d := attr(n, "dir"); d == "ltr" || d == "rtl" || d == "auto" {
		out += ` dir="` + d + `"`
	}
	return out
}
