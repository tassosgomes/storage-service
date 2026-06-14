package upload

import (
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"normal name", "document.pdf", "document.pdf"},
		{"path traversal unix", "../../etc/passwd", "passwd"},
		{"path traversal windows", `C:\Windows\System32\cmd.exe`, "cmd.exe"},
		{"null byte", "file\x00.pdf", "file.pdf"},
		{"control char", "file\x01.pdf", "file.pdf"},
		{"empty string", "", "file"},
		{"only dots", "...", "file"},
		{"only slash", "/", "file"},
		{"deep path", "/very/deep/path/to/file.txt", "file.txt"},
		{"long name", strings.Repeat("a", 300) + ".pdf", strings.Repeat("a", 255-4) + ".pdf"},
		{"unicode", "文件.pdf", "文件.pdf"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeFilename(tc.input)
			if got != tc.want {
				t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestSanitizeFilenameMaxLen(t *testing.T) {
	name := SanitizeFilename(strings.Repeat("x", 300))
	if len(name) > maxFilenameLen {
		t.Errorf("len = %d, want <= %d", len(name), maxFilenameLen)
	}
}
