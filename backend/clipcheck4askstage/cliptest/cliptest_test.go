package cliptest

import (
	"bytes"
	"image"
	"testing"
)

func TestBuilders(t *testing.T) {
	if b := Box("free", []byte("ab")); len(b) != 10 || string(b[4:8]) != "free" {
		t.Fatalf("box %q", b)
	}
	if h := Header64(1000, 5); len(h) != 36 || h[0] != 1 {
		t.Fatal("header64")
	}
	if f := MP4(1000, 1); !bytes.Contains(f, []byte("mp4a")) || !bytes.Contains(f, []byte("avc1")) {
		t.Fatal("mp4")
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(JPEG(8, 4))); err != nil || format != "jpeg" || cfg.Width != 8 {
		t.Fatal("jpeg", err)
	}
}
