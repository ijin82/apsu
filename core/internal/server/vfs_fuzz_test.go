package server

import (
	"os"
	"strings"
	"testing"
)

func FuzzSplitPath(f *testing.F) {
	for _, seed := range []string{"", "/", "/Photos", "/Photos/vacation/1.jpg", "Photos/x", "//a"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		top, sub := splitPath(input)
		if sub == "" || !strings.HasPrefix(sub, "/") {
			t.Fatalf("splitPath(%q) returned invalid subpath %q", input, sub)
		}
		if strings.Contains(top, "/") {
			t.Fatalf("splitPath(%q) returned top %q containing a slash", input, top)
		}
	})
}

func FuzzResolveSecurePath(f *testing.F) {
	base, err := os.MkdirTemp("", "apsu-fuzz-base-")
	if err != nil {
		f.Fatalf("failed to create fuzz base: %v", err)
	}
	f.Cleanup(func() { _ = os.RemoveAll(base) })

	for _, seed := range []string{"", "/", "file.txt", "../escape", "a/../../b", "/etc/passwd", "sub/dir/file"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, sub string) {
		resolved, err := resolveSecurePath(base, sub)
		if err != nil {
			return
		}
		if !isUnderDir(resolved, base) {
			t.Fatalf("resolveSecurePath(%q, %q) escaped base: %q", base, sub, resolved)
		}
	})
}
