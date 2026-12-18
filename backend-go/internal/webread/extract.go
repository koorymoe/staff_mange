package webread

import (
	"io"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	maxLinks    = 200
	maxContacts = 12
	maxImages   = 15
	maxJSONLD   = 4000
)

// extractHTML يطلّع النص المقروء والعنوان والوصف والروابط من صفحة HTML.
// الهدف نص ينقرا بالترتيب (عناوين، فقرات، قوائم، جداول) بلا سكربتات وقوائم تنقّل.
func extractHTML(r io.Reader, base *url.URL, p *Page) {
	doc, err := html.Parse(r)
	if err != nil {
		return
	}
	x := &extractor{base: base, p: p, seenLink: map[string]bool{}, seenContact: map[string]bool{}}
	x.findBase(doc)
	x.walk(doc, false)
	p.Text = tidyText(x.b.String())
	if p.Title == "" {
		p.Title = x.ogTitle
	}
	if p.Description == "" {
		p.Description = x.ogDesc
	}
	p.Title, p.Description = squash(p.Title), squash(p.Description)
	if ld := strings.TrimSpace(x.jsonld.String()); ld != "" {
		p.JSONLD = cut(squash(ld), maxJSONLD)
	}
	p.ScriptHeavy = x.scripts >= 3 && len([]rune(p.Text)) < 400
}

type extractor struct {
	base        *url.URL
	p           *Page
	b           strings.Builder
	jsonld      strings.Builder
	ogTitle     string
	ogDesc      string
	scripts     int
	seenLink    map[string]bool
	seenContact map[string]bool
}

// findBase يحترم <base href> إذا موجود.
func (x *extractor) findBase(n *html.Node) {
	if n.Type == html.ElementNode && n.DataAtom == atom.Base {
		if h := attr(n, "href"); h != "" {
			if u, err := x.base.Parse(h); err == nil {
				x.base = u
			}
		}
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		x.findBase(c)
	}
}

// walk يمشي بالشجرة. noText = نجمع الروابط بس (القائمة العلوية مثلاً) بلا نصها.
func (x *extractor) walk(n *html.Node, noText bool) {
	switch n.Type {
	case html.TextNode:
		if !noText {
			x.text(n.Data)
		}
		return
	case html.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			x.walk(c, noText)
		}
		return
	}

	switch n.DataAtom {
	case atom.Html:
		if l := attr(n, "lang"); l != "" {
			x.p.Lang = l
		}
	case atom.Title:
		if x.p.Title == "" {
			x.p.Title = textOf(n)
		}
		return
	case atom.Meta:
		x.meta(n)
		return
	case atom.Script:
		if strings.Contains(strings.ToLower(attr(n, "type")), "ld+json") && x.jsonld.Len() < maxJSONLD {
			x.jsonld.WriteString(textOf(n) + "\n")
		} else {
			x.scripts++
		}
		return
	case atom.Style, atom.Noscript, atom.Template, atom.Svg, atom.Math, atom.Canvas, atom.Iframe,
		atom.Object, atom.Embed, atom.Select, atom.Option, atom.Input, atom.Textarea, atom.Link, atom.Head:
		if n.DataAtom == atom.Head {
			// العنوان والوصف داخل head — بلا نص
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				x.walk(c, true)
			}
		}
		return
	case atom.Nav:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			x.walk(c, true)
		}
		return
	case atom.A:
		x.link(n)
	case atom.Img:
		if alt := squash(attr(n, "alt")); alt != "" && len(x.p.Images) < maxImages && !noText {
			x.p.Images = append(x.p.Images, cut(alt, 120))
		}
		return
	case atom.Br:
		if !noText {
			x.b.WriteString("\n")
		}
		return
	case atom.Hr:
		if !noText {
			x.b.WriteString("\n\n")
		}
		return
	}
	if hidden(n) {
		return
	}

	pre, post := "", ""
	if !noText {
		switch n.DataAtom {
		case atom.H1:
			pre, post = "\n\n# ", "\n"
		case atom.H2:
			pre, post = "\n\n## ", "\n"
		case atom.H3, atom.H4, atom.H5, atom.H6:
			pre, post = "\n\n### ", "\n"
		case atom.Li, atom.Dt:
			pre, post = "\n- ", ""
		case atom.Dd:
			pre, post = "\n  ", ""
		case atom.Tr:
			pre, post = "\n", ""
		case atom.Td, atom.Th:
			pre, post = " | ", ""
		case atom.P, atom.Div, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Main, atom.Aside,
			atom.Ul, atom.Ol, atom.Dl, atom.Table, atom.Form, atom.Figure, atom.Figcaption, atom.Blockquote,
			atom.Address, atom.Pre, atom.Caption, atom.Details, atom.Summary, atom.Fieldset, atom.Body:
			pre, post = "\n", "\n"
		}
	}
	x.b.WriteString(pre)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		x.walk(c, noText)
	}
	x.b.WriteString(post)
}

func (x *extractor) text(s string) {
	s = wsRe.ReplaceAllString(s, " ")
	if strings.TrimSpace(s) == "" {
		if x.b.Len() > 0 && !strings.HasSuffix(x.b.String(), " ") {
			x.b.WriteString(" ")
		}
		return
	}
	x.b.WriteString(s)
}

func (x *extractor) meta(n *html.Node) {
	key := strings.ToLower(attr(n, "name"))
	if key == "" {
		key = strings.ToLower(attr(n, "property"))
	}
	val := attr(n, "content")
	switch key {
	case "description":
		x.p.Description = val
	case "og:description", "twitter:description":
		if x.ogDesc == "" {
			x.ogDesc = val
		}
	case "og:title", "twitter:title":
		if x.ogTitle == "" {
			x.ogTitle = val
		}
	case "og:site_name", "application-name":
		if x.p.SiteName == "" {
			x.p.SiteName = squash(val)
		}
	}
}

func (x *extractor) link(n *html.Node) {
	h := strings.TrimSpace(attr(n, "href"))
	if h == "" || strings.HasPrefix(h, "#") {
		return
	}
	low := strings.ToLower(h)
	if strings.HasPrefix(low, "tel:") || strings.HasPrefix(low, "mailto:") {
		c := strings.TrimSpace(h[strings.Index(h, ":")+1:])
		if i := strings.IndexAny(c, "?"); i >= 0 {
			c = c[:i]
		}
		if c, err := url.PathUnescape(c); err == nil && c != "" && !x.seenContact[c] && len(x.p.Contacts) < maxContacts {
			x.seenContact[c] = true
			x.p.Contacts = append(x.p.Contacts, c)
		}
		return
	}
	u, err := x.base.Parse(h)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return
	}
	u.Fragment, u.RawFragment = "", ""
	s := u.String()
	if x.seenLink[s] || len(x.p.Links) >= maxLinks {
		return
	}
	x.seenLink[s] = true
	t := squash(textOf(n))
	if t == "" {
		t = squash(attr(n, "title"))
	}
	if t == "" {
		t = squash(attr(n, "aria-label"))
	}
	x.p.Links = append(x.p.Links, Link{URL: s, Text: cut(t, 80)})
}

// hidden عنصر مخفي صراحة (hidden أو aria-hidden أو display:none).
func hidden(n *html.Node) bool {
	for _, a := range n.Attr {
		switch strings.ToLower(a.Key) {
		case "hidden":
			return true
		case "aria-hidden":
			if strings.EqualFold(a.Val, "true") {
				return true
			}
		case "style":
			v := strings.ReplaceAll(strings.ToLower(a.Val), " ", "")
			if strings.Contains(v, "display:none") || strings.Contains(v, "visibility:hidden") {
				return true
			}
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var f func(*html.Node, bool)
	f = func(c *html.Node, root bool) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
			b.WriteString(" ")
			return
		}
		// سكربت أو ستايل جوّه العنصر ما ينقرا (السكربت نفسه ينقرا بس إذا هو المطلوب: JSON-LD)
		if !root && c.Type == html.ElementNode && (c.DataAtom == atom.Script || c.DataAtom == atom.Style) {
			return
		}
		for k := c.FirstChild; k != nil; k = k.NextSibling {
			f(k, false)
		}
	}
	f(n, true)
	return strings.TrimSpace(b.String())
}

var (
	wsRe        = regexp.MustCompile(`[\s\x{00a0}\x{200b}\x{200c}\x{200d}\x{2060}\x{feff}]+`)
	spaceRunRe  = regexp.MustCompile(`[ \t]+`)
	blankRunsRe = regexp.MustCompile(`\n{3,}`)
)

func squash(s string) string { return strings.TrimSpace(wsRe.ReplaceAllString(s, " ")) }

// tidyText يرتّب النص: مسافات زايدة، أسطر فاضية، وأسطر بلا معنى (| أو - لحالها).
func tidyText(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	prev := ""
	for _, l := range lines {
		l = strings.TrimSpace(spaceRunRe.ReplaceAllString(l, " "))
		l = strings.TrimSpace(strings.TrimPrefix(l, "|"))
		switch l {
		case "-", "|", "#", "##", "###", "- |":
			continue
		}
		if l != "" && l == prev {
			continue // نفس السطر مكرر ورا بعضه (قوائم مكررة للموبايل والحاسبة)
		}
		out = append(out, l)
		if l != "" {
			prev = l
		}
	}
	return strings.TrimSpace(blankRunsRe.ReplaceAllString(strings.Join(out, "\n"), "\n\n"))
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
