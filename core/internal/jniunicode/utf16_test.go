package jniunicode

import "testing"

func TestUnitsPreservesSupplementaryAndNUL(t *testing.T) {
	got := Units("A😀\x00B")
	want := []uint16{'A', 0xD83D, 0xDE00, 0x0000, 'B'}
	if len(got) != len(want) {
		t.Fatalf("Units() length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Units()[%d] = %#x, want %#x", i, got[i], want[i])
		}
	}
	if len(Units("")) != 0 {
		t.Fatal("Units(empty) should be empty")
	}
}
