package live

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
)

// FPVersion changes whenever Fingerprint or Template does, so a reader can
// tell new bugs from renamed ones.
const FPVersion = 1

var (
	urlRe    = regexp.MustCompile(`(?i)\b(https?)://([^\s/"'?#]+)[^\s"']*`)
	emailRe  = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)
	quotedRe = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"?|`[^`]*`?|„[^“”]*[“”]?|“[^”]*”?|«[^»]*»?")
	singleRe = regexp.MustCompile(`(^|[^\pL\pN])'[^']*'`)
	tokenRe  = regexp.MustCompile(`\b[A-Za-z0-9_-]{24,}\b|\bsk-[A-Za-z0-9_-]+`)
	numberRe = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
)

// Scrub removes what may be the user's own data or a secret from an error
// text: quoted strings, URL paths and queries (an API key can sit there),
// mail addresses and long tokens. The rest is the code's own wording.
func Scrub(s string) string {
	s = urlRe.ReplaceAllStringFunc(s, func(u string) string {
		m := urlRe.FindStringSubmatch(u)
		host := m[2]
		if i := strings.LastIndexByte(host, '@'); i >= 0 {
			host = host[i+1:]
		}
		return m[1] + "://" + host + "/…"
	})
	s = quotedRe.ReplaceAllString(s, `"…"`)
	s = singleRe.ReplaceAllString(s, `$1'…'`)
	s = emailRe.ReplaceAllString(s, "…")
	s = tokenRe.ReplaceAllString(s, "…")
	return clip(strings.TrimSpace(s), 400)
}

// Template is the shape of an error text: scrubbed, numbers removed, so the
// same bug over different data gives one class.
func Template(s string) string {
	return clip(numberRe.ReplaceAllString(Scrub(s), "N"), 120)
}

// Fingerprint names the bug behind an event: where it happened, what kind
// of error it was, which function it came from.
func Fingerprint(source, step, class, frame string) string {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s", source, step, class, frame)
	return fmt.Sprintf("%016x", h.Sum64())
}

// FuncName shortens a runtime function name to "pkg.(*Type).Method".
func FuncName(full string) string {
	return full[strings.LastIndexByte(full, '/')+1:]
}
