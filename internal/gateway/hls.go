package gateway

import (
	"net/url"
	"strings"
)

// rewriteM3U8 rewrites segment URIs and tag URI="..." attributes in an HLS
// playlist against baseURL using wrap(resolvedURL).
func rewriteM3U8(manifest string, baseURL *url.URL, wrap func(resolved string) string) string {
	lines := strings.Split(manifest, "\n")
	for i, rawLine := range lines {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			lines[i] = rewriteTagURIAttr(line, baseURL, wrap)
			continue
		}
		if resolved := resolveRef(baseURL, trimmed); resolved != "" {
			lines[i] = wrap(resolved)
		}
	}
	return strings.Join(lines, "\n")
}

func rewriteTagURIAttr(line string, baseURL *url.URL, wrap func(resolved string) string) string {
	const attr = `URI="`
	idx := strings.Index(line, attr)
	if idx < 0 {
		return line
	}
	start := idx + len(attr)
	end := strings.IndexByte(line[start:], '"')
	if end < 0 {
		return line
	}
	orig := line[start : start+end]
	resolved := resolveRef(baseURL, orig)
	if resolved == "" {
		return line
	}
	return line[:start] + wrap(resolved) + line[start+end:]
}

func resolveRef(baseURL *url.URL, ref string) string {
	if ref == "" || baseURL == nil {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return baseURL.ResolveReference(u).String()
}
