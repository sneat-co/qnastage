package clipcheck4amastage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/sneat-co/amastage/backend/clipcheck4amastage/cliptest"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

const capClip = dbo4amastage.ClipMaxBytes + 1

func TestCheckClip_Accepts(t *testing.T) {
	for _, tc := range []struct {
		millis   uint32
		channels uint16
		seconds  int
	}{
		{21000, 1, 21}, {20400, 2, 21}, {30000, 1, 30}, {30900, 1, 30}, {31000, 1, 30}, {0, 1, 1},
	} {
		clip, err := CheckClip(cliptest.MP4(tc.millis, tc.channels), capClip)
		if err != nil || clip.Seconds != tc.seconds || clip.Channels != int(tc.channels) {
			t.Errorf("%d ms: got %+v, %v; want %d s", tc.millis, clip, err, tc.seconds)
		}
	}
	// A 64-bit header, a 64-bit box size and a box running to the end.
	big := cliptest.Box("free")
	big = append([]byte{0, 0, 0, 1, 'f', 'r', 'e', 'e', 0, 0, 0, 0, 0, 0, 0, 16}, big[8:]...)
	file := append(cliptest.File(cliptest.Header64(1000, 21000), cliptest.Track("vide", "avc1", 21000, 0), cliptest.Track("soun", "mp4a", 21000, 1)), big...)
	file = append(file, 0, 0, 0, 0, 'm', 'd', 'a', 't', 9, 9)
	if clip, err := CheckClip(file, capClip); err != nil || clip.Seconds != 21 {
		t.Fatalf("64-bit forms: %+v, %v", clip, err)
	}
	// Other top-level and moov boxes are skipped.
	withUdta := cliptest.File(cliptest.Header(1000, 5000), cliptest.Box("udta"), cliptest.Track("vide", "avc1", 5000, 0), cliptest.Track("soun", "mp4a", 5000, 1))
	if _, err := CheckClip(withUdta, capClip); err != nil {
		t.Fatal(err)
	}
}

func TestCheckClip_Refuses(t *testing.T) {
	v, a := cliptest.Track("vide", "avc1", 5000, 0), cliptest.Track("soun", "mp4a", 5000, 1)
	h := cliptest.Header(1000, 5000)
	stsdTwo := cliptest.Box("trak", cliptest.Box("mdia", cliptest.Box("hdlr", make([]byte, 12)), cliptest.Box("mdhd", h),
		cliptest.Box("minf", cliptest.Box("stbl", cliptest.Box("stsd", append(make([]byte, 8), append(cliptest.Box("avc1"), cliptest.Box("avc1")...)...))))))
	shortAudio := cliptest.Box("trak", cliptest.Box("mdia", append(cliptest.Box("hdlr", []byte("\x00\x00\x00\x00\x00\x00\x00\x00soun")),
		append(cliptest.Box("mdhd", h), cliptest.Box("minf", cliptest.Box("stbl", cliptest.Box("stsd", append(make([]byte, 8), cliptest.Box("mp4a", make([]byte, 4))...))))...)...)))
	cases := map[string]struct {
		file []byte
		want error
	}{
		"empty":              {nil, ErrFormat},
		"too large":          {make([]byte, capClip), ErrTooLarge},
		"not ftyp first":     {cliptest.Box("moov"), ErrFormat},
		"truncated box":      {[]byte{0, 0, 0, 9, 'f', 't', 'y', 'p'}, ErrFormat},
		"short tail":         {append(cliptest.Box("ftyp"), 1, 2, 3), ErrFormat},
		"short 64-bit":       {[]byte{0, 0, 0, 1, 'f', 't', 'y', 'p', 0}, ErrFormat},
		"size under header":  {[]byte{0, 0, 0, 4, 'f', 't', 'y', 'p'}, ErrFormat},
		"no moov":            {cliptest.Box("ftyp"), ErrFormat},
		"no mvhd":            {append(cliptest.Box("ftyp"), cliptest.Box("moov", v, a)...), ErrFormat},
		"bad moov":           {append(cliptest.Box("ftyp"), cliptest.Box("moov", []byte{1})...), ErrFormat},
		"short mvhd":         {cliptest.File([]byte{0}, v, a), ErrFormat},
		"zero timescale":     {cliptest.File(cliptest.Header(0, 5), v, a), ErrFormat},
		"mvhd too long":      {cliptest.File(cliptest.Header(1000, 31001), v, a), ErrTooLong},
		"mvhd far too long":  {cliptest.File(cliptest.Header64(1, 1<<62), v, a), ErrTooLong},
		"track too long":     {cliptest.File(h, cliptest.Track("vide", "avc1", 31500, 0), a), ErrTooLong},
		"track bad mdhd":     {cliptest.File(h, cliptest.Box("trak", cliptest.Box("mdia", cliptest.Box("hdlr", make([]byte, 12)), cliptest.Box("mdhd", []byte{0}))), a), ErrFormat},
		"track no hdlr":      {cliptest.File(h, cliptest.Box("trak", cliptest.Box("mdia")), a), ErrFormat},
		"track short hdlr":   {cliptest.File(h, cliptest.Box("trak", cliptest.Box("mdia", cliptest.Box("hdlr", []byte{1}))), a), ErrFormat},
		"track no mdhd":      {cliptest.File(h, cliptest.Box("trak", cliptest.Box("mdia", cliptest.Box("hdlr", make([]byte, 12)))), a), ErrFormat},
		"track no stsd":      {cliptest.File(h, cliptest.Box("trak", cliptest.Box("mdia", cliptest.Box("hdlr", make([]byte, 12)), cliptest.Box("mdhd", h))), a), ErrFormat},
		"two sample entries": {cliptest.File(h, stsdTwo, a), ErrFormat},
		"short mp4a":         {cliptest.File(h, v, shortAudio), ErrFormat},
		"WebM-like track":    {cliptest.File(h, cliptest.Track("vide", "vp09", 5000, 0), a), ErrFormat},
		"no audio":           {cliptest.File(h, v), ErrFormat},
		"two videos":         {cliptest.File(h, v, v, a), ErrFormat},
		"six channels":       {cliptest.File(h, v, cliptest.Track("soun", "mp4a", 5000, 6)), ErrFormat},
		"text track":         {cliptest.File(h, v, a, cliptest.Track("text", "tx3g", 5000, 0)), ErrFormat},
	}
	for name, tc := range cases {
		if _, err := CheckClip(tc.file, capClip); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
	// A bad box inside moov's track list surfaces from the track.
	bad := bytes.Clone(cliptest.MP4(5000, 1))
	binary.BigEndian.PutUint32(bad[len(bad)-17-len(cliptest.Track("soun", "mp4a", 5000, 1))+8:], 0xffff)
	if _, err := CheckClip(bad, capClip); err == nil {
		t.Fatal("a corrupt track passed")
	}
}

// FuzzCheckClip: no input panics.
func FuzzCheckClip(f *testing.F) {
	f.Add(cliptest.MP4(21000, 1))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = CheckClip(b, capClip) })
}

func TestCheckClip_RandomBytesNeverPanic(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	base := cliptest.MP4(21000, 1)
	for range 2000 {
		b := bytes.Clone(base)
		b[r.IntN(len(b))] = byte(r.IntN(256))
		_, _ = CheckClip(b, capClip)
	}
}

func TestReencodeStill(t *testing.T) {
	out, err := ReencodeStill(cliptest.JPEG(640, 360), dbo4amastage.StillMaxBytes+1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(out)); err != nil || format != "jpeg" || cfg.Width != 640 {
		t.Fatalf("re-encoded: %v %s %v", cfg, format, err)
	}
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewGray(image.Rect(0, 0, 4, 4)))
	truncated := cliptest.JPEG(64, 64)
	truncated = truncated[:len(truncated)/2]
	for name, tc := range map[string]struct {
		b    []byte
		want error
	}{
		"too large file": {make([]byte, 10), ErrTooLarge},
		"too wide":       {cliptest.JPEG(1281, 10), ErrTooLarge},
		"too tall":       {cliptest.JPEG(10, 1281), ErrTooLarge},
		"png":            {pngBytes.Bytes(), ErrFormat},
		"garbage":        {[]byte("nope"), ErrFormat},
		"truncated":      {truncated, ErrFormat},
	} {
		capBytes := dbo4amastage.StillMaxBytes + 1
		if name == "too large file" {
			capBytes = 10
		}
		if _, err := ReencodeStill(tc.b, capBytes); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
}

func TestReencodeStill_LargeOutputRefused(t *testing.T) {
	// A noisy 1280×1280 picture re-encodes over 200 KB.
	img := image.NewGray(image.Rect(0, 0, 1280, 1280))
	r := rand.New(rand.NewPCG(3, 4))
	for i := range img.Pix {
		img.Pix[i] = uint8(r.IntN(256))
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 100})
	src := b.Bytes()
	if _, err := ReencodeStill(src, len(src)+1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}
