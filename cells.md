# A cell as an element of its own

A cell is a plain `<div>` now, built by a small class (`web/src/output.js`). It
could be an element that looks after its own content, whatever that is:

```html
<rag-cell stream="stdout">text</rag-cell>
<rag-cell><img src="/file?uri=…"></rag-cell>
```

- **The text stays in the page's own DOM**, in a slot, so that the page's style
  sheet reaches it. The gutter's icon and the fold button would be in the
  element's shadow root.
- **Text comes in the stream**, as now: most output is a few lines, what's
  running is still changing, and one stream keeps stdout, stderr and what's
  typed in order. What's heavy, as a picture, is a link the cell loads. Old
  lines are already fetched as they come near the view.
- **It needs no style for each platform**, as the console has only its fonts
  and colors from them, in variables, which reach a shadow root.

Tried, in Chromium only, with a few small cells: the page's styles apply to the
text, and dragging across three cells selects their text and none of their parts.

It's worth doing with a second kind of cell, for a picture or a file shown in the
output, as then there are two to design it for.

To find out first:

- Whether selecting across cells works in WebKit, which the Linux and Mac
  windows use.
- How rules that depend on what's around a cell, such as its command being
  folded or selected, would reach its parts.
- What serves a picture a program prints, which is in no file. In VS Code,
  nothing serves files by URL, so there it would stay a blob.
