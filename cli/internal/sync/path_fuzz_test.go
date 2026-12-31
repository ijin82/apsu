package sync

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzIsPathWithin(f *testing.F) {
	f.Add("/base", "/base/file")
	f.Add("/base", "/base/../other")
	f.Add("/base", "/base2")
	f.Add("", "x")
	f.Fuzz(func(t *testing.T, root, target string) {
		within := isPathWithin(root, target)
		rel, err := filepath.Rel(root, target)
		if err != nil {
			if within {
				t.Fatalf("isPathWithin(%q, %q) returned true despite Rel error %v", root, target, err)
			}
			return
		}
		expected := rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
		if within != expected {
			t.Fatalf("isPathWithin(%q, %q) = %v, expected %v (rel=%q)", root, target, within, expected, rel)
		}
	})
}

func FuzzIsProtectedPath(f *testing.F) {
	for _, seed := range []string{"/", "/etc", "/home", "/home/user/Music", "/tmp", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, path string) {
		_, _ = IsProtectedPath(path)
	})
}
