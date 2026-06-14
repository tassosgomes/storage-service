package storage

import (
	"regexp"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"
)

// ulidPattern matches a 26-character Crockford Base32 ULID.
var ulidPattern = regexp.MustCompile(`^[0123456789ABCDEFGHJKMNPQRSTVWXYZ]{26}$`)

func TestNewObjectKey(t *testing.T) {
	tests := []struct {
		name             string
		originalFilename string
		wantExtSuffix    string
		wantNoExt        bool
	}{
		{"pdf file", "document.pdf", ".pdf", false},
		{"jpg uppercase", "Photo.JPG", ".jpg", false},
		{"no extension", "README", "", true},
		{"multiple dots", "archive.tar.gz", ".gz", false},
		{"hidden file", ".env", ".env", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			key := NewObjectKey(tc.originalFilename)

			parts := strings.SplitN(key, "/", 2)
			if len(parts) != 2 {
				t.Fatalf("key %q: expected <prefix>/<name>, got no slash", key)
			}
			prefix, rest := parts[0], parts[1]

			if len(prefix) != 2 {
				t.Errorf("prefix %q: want length 2, got %d", prefix, len(prefix))
			}

			if tc.wantNoExt {
				if !ulidPattern.MatchString(rest) {
					t.Errorf("rest %q: expected bare ULID", rest)
				}
			} else {
				if !strings.HasSuffix(rest, tc.wantExtSuffix) {
					t.Errorf("rest %q: expected suffix %q", rest, tc.wantExtSuffix)
				}
				ulidPart := strings.TrimSuffix(rest, tc.wantExtSuffix)
				if !ulidPattern.MatchString(ulidPart) {
					t.Errorf("ULID part %q: does not match ULID pattern", ulidPart)
				}
			}

			// The prefix must be the first 2 characters of the ULID part.
			ulidPart := rest
			if !tc.wantNoExt {
				ulidPart = strings.TrimSuffix(rest, tc.wantExtSuffix)
			}
			if prefix != ulidPart[:2] {
				t.Errorf("prefix %q != first 2 chars of ULID %q", prefix, ulidPart)
			}
		})
	}
}

func TestNewObjectKeyUniqueness(t *testing.T) {
	const n = 100
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		key := NewObjectKey("file.pdf")
		if _, dup := seen[key]; dup {
			t.Fatalf("duplicate key generated: %s", key)
		}
		seen[key] = struct{}{}
	}
}

func TestNewPublicID(t *testing.T) {
	id := NewPublicID()
	if _, err := ulid.ParseStrict(id); err != nil {
		t.Errorf("NewPublicID() = %q: not a valid ULID: %v", id, err)
	}

	id2 := NewPublicID()
	if id == id2 {
		t.Error("two consecutive NewPublicID() calls returned the same ID")
	}
}
