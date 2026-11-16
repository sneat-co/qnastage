// Package clipcheck4askstage checks a recorded clip from its own bytes, before
// any paid step (backstage docs/askstage/VIDEO_QUESTIONS_SHEET.md, V3 and
// Sheet V5): an MP4 with exactly one H.264 video track and one AAC sound
// track, every track at most 31 seconds; and a still picture, a JPEG of at
// most 1280 pixels a side, decoded and re-encoded so its hidden data
// (location and others) is dropped. Nothing is converted. The
// sub-package cliptest builds such files for tests.
package clipcheck4askstage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"

	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Refusals, each the viewer's message in the facade.
var (
	ErrTooLarge = errors.New("clipcheck: the file reaches its cap")
	ErrTooLong  = errors.New("clipcheck: a track is over 31 seconds")
	ErrFormat   = errors.New("clipcheck: not an MP4 with one H.264 and one AAC track")
)

// Clip is what the check read from a clip.
type Clip struct {
	// Seconds is the longest track in whole seconds, rounded up and capped
	// at 30 (the stored length; dbo4askstage.ClipMaxSeconds).
	Seconds  int
	Channels int
}

type box struct {
	kind string
	body []byte
}

// boxes splits b into its boxes. A size of 1 takes a 64-bit size, 0 runs to
// the end.
func boxes(b []byte) ([]box, error) {
	var out []box
	for len(b) > 0 {
		if len(b) < 8 {
			return nil, ErrFormat
		}
		size := uint64(binary.BigEndian.Uint32(b))
		kind := string(b[4:8])
		head := uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return nil, ErrFormat
			}
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < head || size > uint64(len(b)) {
			return nil, ErrFormat
		}
		out = append(out, box{kind: kind, body: b[head:size]})
		b = b[size:]
	}
	return out, nil
}

func child(b []byte, kind string) ([]byte, error) {
	list, err := boxes(b)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		if x.kind == kind {
			return x.body, nil
		}
	}
	return nil, ErrFormat
}

// path walks nested boxes.
func path(b []byte, kinds ...string) ([]byte, error) {
	var err error
	for _, k := range kinds {
		if b, err = child(b, k); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// duration reads an mvhd or mdhd body: version, then (32 or 64 bit) times,
// the timescale and the duration. It answers milliseconds.
func duration(b []byte) (int64, error) {
	var scale uint32
	var d uint64
	switch {
	case len(b) >= 24 && b[0] == 0:
		scale, d = binary.BigEndian.Uint32(b[12:]), uint64(binary.BigEndian.Uint32(b[16:]))
	case len(b) >= 36 && b[0] == 1:
		scale, d = binary.BigEndian.Uint32(b[20:]), binary.BigEndian.Uint64(b[24:])
	default:
		return 0, ErrFormat
	}
	if scale == 0 {
		return 0, ErrFormat
	}
	if d > uint64(dbo4askstage.ClipReadMaxSeconds+1)*uint64(scale) { // before d*1000 could overflow
		return 0, ErrTooLong
	}
	return int64(d * 1000 / uint64(scale)), nil
}

// track reads one trak: its handler, its sample entry and its length.
func track(trak []byte) (handler, entry string, millis int64, channels int, err error) {
	hdlr, err := path(trak, "mdia", "hdlr")
	if err != nil || len(hdlr) < 12 {
		return "", "", 0, 0, ErrFormat
	}
	handler = string(hdlr[8:12])
	mdhd, err := path(trak, "mdia", "mdhd")
	if err != nil {
		return "", "", 0, 0, err
	}
	if millis, err = duration(mdhd); err != nil {
		return "", "", 0, 0, err
	}
	stsd, err := path(trak, "mdia", "minf", "stbl", "stsd")
	if err != nil || len(stsd) < 16 {
		return "", "", 0, 0, ErrFormat
	}
	entries, err := boxes(stsd[8:])
	if err != nil || len(entries) != 1 {
		return "", "", 0, 0, ErrFormat
	}
	entry = entries[0].kind
	if entry == "mp4a" {
		// An audio sample entry: 6 reserved, 2 index, 8 reserved, then the
		// channel count.
		if len(entries[0].body) < 18 {
			return "", "", 0, 0, ErrFormat
		}
		channels = int(binary.BigEndian.Uint16(entries[0].body[16:]))
	}
	return handler, entry, millis, channels, nil
}

// CheckClip checks b, the bytes read with a cap of max: a file that reaches
// the cap is refused, then the type box, the tracks and their lengths.
func CheckClip(b []byte, capBytes int) (Clip, error) {
	if len(b) >= capBytes {
		return Clip{}, ErrTooLarge
	}
	top, err := boxes(b)
	if err != nil || len(top) == 0 || top[0].kind != "ftyp" {
		return Clip{}, ErrFormat
	}
	moov, err := child(b, "moov")
	if err != nil {
		return Clip{}, err
	}
	mvhd, err := child(moov, "mvhd")
	if err != nil {
		return Clip{}, err
	}
	longest, err := duration(mvhd)
	if err != nil {
		return Clip{}, err
	}
	list, _ := boxes(moov) // moov parsed already
	var video, audio int
	clip := Clip{}
	for _, x := range list {
		if x.kind != "trak" {
			continue
		}
		handler, entry, millis, channels, err := track(x.body)
		if err != nil {
			return Clip{}, err
		}
		switch {
		case handler == "vide" && entry == "avc1":
			video++
		case handler == "soun" && entry == "mp4a" && channels >= 1 && channels <= 2:
			audio++
			clip.Channels = channels
		default:
			return Clip{}, ErrFormat
		}
		longest = max(longest, millis)
	}
	if video != 1 || audio != 1 {
		return Clip{}, ErrFormat
	}
	if longest > dbo4askstage.ClipReadMaxSeconds*1000 {
		return Clip{}, ErrTooLong
	}
	clip.Seconds = int(max(min((longest+999)/1000, dbo4askstage.ClipMaxSeconds), 1))
	return clip, nil
}

// StillQuality is the re-encoded JPEG's quality.
const StillQuality = 85

// ReencodeStill checks the still picture, read with a cap of max, and
// re-encodes it: a JPEG of at most 1280 pixels a side.
func ReencodeStill(b []byte, capBytes int) ([]byte, error) {
	if len(b) >= capBytes {
		return nil, ErrTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != "jpeg" {
		return nil, ErrFormat
	}
	if cfg.Width > dbo4askstage.StillMaxPixels || cfg.Height > dbo4askstage.StillMaxPixels {
		return nil, ErrTooLarge
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrFormat
	}
	var out bytes.Buffer
	_ = jpeg.Encode(&out, img, &jpeg.Options{Quality: StillQuality}) // a bytes.Buffer never fails a write
	if out.Len() > dbo4askstage.StillMaxBytes {
		return nil, ErrTooLarge
	}
	return out.Bytes(), nil
}
