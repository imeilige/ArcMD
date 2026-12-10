// Defuddle bundle (v0.19.6) embedded for in-app web page extraction.
// Defuddle is MIT-licensed: Copyright (c) 2025 Steph Ango (@kepano).

package clipper

import (
	_ "embed"
	"strings"
)

//go:embed defuddle.js
var defuddleBundleJS string

// DefuddleExtractorJS returns an async-function-compatible script for MyGo's
// Page.EvalContext that isolates Defuddle from CommonJS/AMD globals, extracts
// Markdown content and metadata from the live DOM, and returns a plain JSON
// object.
func DefuddleExtractorJS() string {
	var b strings.Builder
	b.Grow(len(defuddleBundleJS) + 2048)
	b.WriteString("const module = undefined, exports = undefined, define = undefined;\n")
	b.WriteString(defuddleBundleJS)
	b.WriteString("\nconst Defuddle = (self.Defuddle && (self.Defuddle.default || self.Defuddle)) || globalThis.Defuddle;\n")
	b.WriteString("if (!Defuddle) { return null; }\n")
	b.WriteString(defuddleStripHiddenChromeJS)
	b.WriteString("const parsed = new Defuddle(document, { markdown: true, url: location.href }).parse();\n")
	b.WriteString("if (!parsed) { return null; }\n")
	b.WriteString(`return {
  title: parsed.title || document.title || "",
  author: parsed.author || "",
  published: parsed.published || "",
  site: parsed.site || "",
  description: parsed.description || "",
  language: parsed.language || document.documentElement?.lang || "",
  wordCount: typeof parsed.wordCount === "number" ? parsed.wordCount : 0,
  content: parsed.content || "",
  finalUrl: location.href || ""
};`)
	return b.String()
}

// defuddleStripHiddenChromeJS drops tooltip/popover UI from the live DOM before
// Defuddle reads it. Defuddle clones the document and then removes hidden
// elements from that detached clone; a clone has no defaultView, so its
// getComputedStyle cannot see elements a stylesheet hides (only inline styles
// and .hidden / .invisible classes). Sites that build click/hover tooltips in
// the DOM — e.g. the glossary terms on jimmysong.io, whose
// .glossary-tooltip-box stays display:none until clicked — would otherwise leak
// each tooltip title and definition into the extracted article.
const defuddleStripHiddenChromeJS = `(function () {
  if (!document.body) { return; }
  var view = document.defaultView || window;
  var sel = '[role="tooltip"],[class*="tooltip" i],[class*="popover" i],[data-tooltip],[data-tippy-root]';
  var nodes;
  try { nodes = document.querySelectorAll(sel); }
  catch (e) {
    try { nodes = document.querySelectorAll('[role="tooltip"],[class*="tooltip"],[class*="popover"],[data-tooltip],[data-tippy-root]'); }
    catch (e2) { return; }
  }
  function isHidden(el) {
    var inline = el.getAttribute('style') || '';
    if (/(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*hidden|opacity\s*:\s*0)(?:\s*;|\s*$)/i.test(inline)) { return true; }
    try {
      var cs = view.getComputedStyle(el);
      return !!cs && (cs.display === 'none' || cs.visibility === 'hidden' || cs.opacity === '0');
    } catch (e) { return false; }
  }
  for (var i = nodes.length - 1; i >= 0; i--) {
    var el = nodes[i];
    if (el === document.body || el === document.documentElement) { continue; }
    if (el.getAttribute('role') === 'tooltip' || isHidden(el)) {
      if (el.parentNode) { el.parentNode.removeChild(el); }
    }
  }
})();
`
