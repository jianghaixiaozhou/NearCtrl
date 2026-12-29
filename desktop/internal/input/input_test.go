package input

import "testing"

func TestKeyMappingAndClamp(t *testing.T) {
	if MapKeyToVK("Enter", "") != 0x0D {
		t.Fatalf("expected Enter -> 0x0D")
	}
	if MapKeyToVK("c", "") != 'C' {
		t.Fatalf("expected c -> 'C'")
	}
	if MapKeyToVK("", "Digit7") != '7' {
		t.Fatalf("expected Digit7 -> '7'")
	}
	if Clamp01(-0.2) != 0 || Clamp01(1.5) != 1 || Clamp01(0.4) != 0.4 {
		t.Fatalf("Clamp01 failed")
	}
}
