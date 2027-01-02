package storage

import "testing"

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "whitespace", input: "   ", want: ""},
		{name: "plain path", input: "/storage/emulated/0/DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "plain path with spaces", input: "  /storage/emulated/0/My Files  ", want: "/storage/emulated/0/My Files"},
		{name: "trailing slash", input: "/storage/emulated/0/DCIM/", want: "/storage/emulated/0/DCIM"},
		{name: "dot segments", input: "/storage/emulated/0/../0/DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "tree primary URI", input: "content://com.android.externalstorage.documents/tree/primary%3ADCIM", want: "/storage/emulated/0/DCIM"},
		{name: "tree primary URI nested", input: "content://com.android.externalstorage.documents/tree/primary%3ADCIM%2FSub", want: "/storage/emulated/0/DCIM/Sub"},
		{name: "tree primary URI root", input: "content://com.android.externalstorage.documents/tree/primary%3A", want: "/storage/emulated/0"},
		{name: "document primary URI", input: "content://com.android.externalstorage.documents/document/primary%3ADCIM", want: "/storage/emulated/0/DCIM"},
		{name: "legacy tree path", input: "/tree/primary:DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "legacy document path", input: "/document/primary:DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "bare primary prefix", input: "primary:DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "bare home root", input: "home:", want: "/storage/emulated/0/Documents"},
		{name: "bare home prefix", input: "home:Notes", want: "/storage/emulated/0/Documents/Notes"},
		{name: "tree home root", input: "content://com.android.externalstorage.documents/tree/home%3A", want: "/storage/emulated/0/Documents"},
		{name: "tree home nested", input: "content://com.android.externalstorage.documents/tree/home%3ANotes", want: "/storage/emulated/0/Documents/Notes"},
		{name: "tree SD volume URI", input: "content://com.android.externalstorage.documents/tree/1234-5678%3AFolder", want: "/storage/1234-5678/Folder"},
		{name: "document SD volume URI", input: "content://com.android.externalstorage.documents/document/1234-5678%3AFolder", want: "/storage/1234-5678/Folder"},
		{name: "plus preserved", input: "content://com.android.externalstorage.documents/tree/primary%3AC%2B%2B%20Notes", want: "/storage/emulated/0/C++ Notes"},
		{name: "file URI", input: "file:///storage/emulated/0/DCIM", want: "/storage/emulated/0/DCIM"},
		{name: "encoded spaces", input: "content://com.android.externalstorage.documents/tree/primary%3AMy%20Files", want: "/storage/emulated/0/My Files"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizePath(tt.input); got != tt.want {
				t.Fatalf("NormalizePath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
