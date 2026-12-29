package clipboard

import "testing"

func TestClipboardRoundTrip(t *testing.T) {
	m := New()
	want := "NearCtrl 剪贴板同步测试 123"
	if err := m.SetText(want); err != nil {
		t.Fatalf("SetText failed: %v", err)
	}
	got, err := m.GetText()
	if err != nil {
		t.Fatalf("GetText failed: %v", err)
	}
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
