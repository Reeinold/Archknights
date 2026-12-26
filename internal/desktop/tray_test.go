package desktop

import (
	"testing"

	"arknights-linux-launcher/assets"
)

func TestDecodeIconToARGB(t *testing.T) {
	argb, w, h := decodeIconToARGB(assets.IconPNG, 64)
	if w != 64 || h != 64 {
		t.Fatalf("expected 64x64, got %dx%d", w, h)
	}
	if len(argb) != 64*64*4 {
		t.Fatalf("expected %d bytes, got %d", 64*64*4, len(argb))
	}
	nonZero := 0
	for _, b := range argb {
		if b != 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatal("expected non-zero ARGB icon bytes")
	}
}
