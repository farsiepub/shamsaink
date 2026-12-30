# links

Links in a book's text: three short Farsi chapters, right to left, the first with an English box set left to right that
holds five links: to a paragraph of the next chapter (`c2.xhtml#p7`), to one of its own chapter (`#end`), to a whole
chapter (`c3.xhtml`), to a footnote the page does not draw, by a link not marked `noteref` (`#n1`), and to the web. The
second chapter has a link at the top of its second page to a paragraph of that same page (`#p8`), and the last a Farsi
link back to the first. Contents has an entry with a fragment (`c2.xhtml#p7`).

Tests: `e2e/scenarios/links.txt`, the links tapped and the way back; `reader/booklink_test.go`, where each leads.

The text is ours, written for these tests (Apache-2.0, as the repository).
