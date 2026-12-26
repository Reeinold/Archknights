package hashutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCRC64Bytes(t *testing.T) {
	// Standard Aliyun OSS / CRC64-ECMA-182 (XZ) check value for "123456789"
	got := CRC64Bytes([]byte("123456789"))
	want := "11051210869376104954"
	if got != want {
		t.Fatalf("CRC64Bytes(123456789) = %s, want %s", got, want)
	}
}

func TestCRC64File(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.bin")
	if err := os.WriteFile(p, []byte("123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	var lastRead, lastTotal int64
	got, err := CRC64File(p, func(r, tot int64) {
		lastRead = r
		lastTotal = tot
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "11051210869376104954" {
		t.Fatalf("CRC64File = %s, want 11051210869376104954", got)
	}
	if lastRead != 9 || lastTotal != 9 {
		t.Fatalf("progress = (%d, %d), want (9, 9)", lastRead, lastTotal)
	}
}

func TestObjectHash(t *testing.T) {
	got := ObjectHash("Arknights_EN", "1.0.0", "basis/path")
	if got == "" {
		t.Fatal("expected non-empty hash")
	}
	// Deterministic check
	if got2 := ObjectHash("Arknights_EN", "1.0.0", "basis/path"); got != got2 {
		t.Fatalf("ObjectHash not deterministic: %s vs %s", got, got2)
	}
}
