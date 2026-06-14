package upload

import (
	"path/filepath"
	"strings"
	"unicode"
)

const maxFilenameLen = 255

// SanitizeFilename returns a safe filename for use in HTTP headers and metadata.
// It strips directory traversal sequences, null bytes, control characters, and
// trims the result to maxFilenameLen bytes. Returns "file" if the sanitized
// result would be empty.
func SanitizeFilename(name string) string {
	// Reject null bytes and control characters.
	name = strings.Map(func(r rune) rune {
		if r == 0 || unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)

	// Normalize Windows path separators so filepath.Base works cross-platform.
	name = strings.ReplaceAll(name, `\`, `/`)

	// Strip directory prefix to prevent traversal.
	name = filepath.Base(name)

	// filepath.Base returns "." for empty input, "/" for "/", and "file.." for "..".
	// Treat any result that is empty or consists only of dots or slashes as unsafe.
	if name == "" || name == "." || name == "/" || strings.Trim(name, ".") == "" {
		return "file"
	}

	// Truncate to maxFilenameLen without breaking a UTF-8 sequence.
	if len(name) > maxFilenameLen {
		ext := filepath.Ext(name)
		if len(ext) < maxFilenameLen {
			base := strings.TrimSuffix(name, ext)
			maxBase := maxFilenameLen - len(ext)
			if len([]rune(base)) > maxBase {
				base = string([]rune(base)[:maxBase])
			}
			name = base + ext
		} else {
			name = string([]rune(name)[:maxFilenameLen])
		}
	}

	return name
}
