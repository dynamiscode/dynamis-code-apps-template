package files

// PreviewableMIME reports whether a detected MIME type may be served inline
// for in-browser preview when a caller explicitly asks (?preview=1). The
// allowlist is explicit and excludes scriptable types (HTML, SVG) outright;
// anything not listed keeps the default attachment disposition.
func PreviewableMIME(detected string) bool {
	switch detected {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "text/plain":
		return true
	default:
		return false
	}
}
