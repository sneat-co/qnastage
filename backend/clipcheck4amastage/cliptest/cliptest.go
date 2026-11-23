// Package cliptest builds small MP4 and JPEG files for the clip check's and
// the video steps' tests. Nothing here is real media: only the boxes the
// check reads.
package cliptest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
)

// Box is one MP4 box: its four-character kind and its body.
func Box(kind string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	out := make([]byte, 8, 8+len(b))
	binary.BigEndian.PutUint32(out, uint32(8+len(b)))
	copy(out[4:], kind)
	return append(out, b...)
}

// Header is an mvhd or mdhd body, version 0: timescale and duration.
func Header(timescale, duration uint32) []byte {
	b := make([]byte, 24)
	binary.BigEndian.PutUint32(b[12:], timescale)
	binary.BigEndian.PutUint32(b[16:], duration)
	return b
}

// Header64 is the version 1 form.
func Header64(timescale uint32, duration uint64) []byte {
	b := make([]byte, 36)
	b[0] = 1
	binary.BigEndian.PutUint32(b[20:], timescale)
	binary.BigEndian.PutUint64(b[24:], duration)
	return b
}

// Track is a trak box of handler ("vide", "soun"), sample entry ("avc1",
// "mp4a"), length in milliseconds and channels (for mp4a).
func Track(handler, entry string, millis uint32, channels uint16) []byte {
	hdlr := make([]byte, 12)
	copy(hdlr[8:], handler)
	sample := make([]byte, 18)
	binary.BigEndian.PutUint16(sample[16:], channels)
	stsd := append(make([]byte, 8), Box(entry, sample)...)
	return Box("trak", Box("mdia",
		Box("hdlr", hdlr),
		Box("mdhd", Header(1000, millis)),
		Box("minf", Box("stbl", Box("stsd", stsd)))))
}

// MP4 is a phone recording of millis milliseconds: one H.264 video track
// and one AAC track of channels.
func MP4(millis uint32, channels uint16) []byte {
	return File(Header(1000, millis), Track("vide", "avc1", millis, 2), Track("soun", "mp4a", millis, channels))
}

// File is an ftyp box, then a moov of mvhd and the tracks, then an mdat.
func File(mvhd []byte, tracks ...[]byte) []byte {
	return bytes.Join([][]byte{
		Box("ftyp", []byte("isom\x00\x00\x02\x00isomiso2avc1mp41")),
		Box("moov", append([][]byte{Box("mvhd", mvhd)}, tracks...)...),
		Box("mdat", []byte("not media")),
	}, nil)
}

// JPEG is a w×h grey picture.
func JPEG(w, h int) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = color.Gray{Y: uint8(i)}.Y
	}
	var out bytes.Buffer
	_ = jpeg.Encode(&out, img, nil)
	return out.Bytes()
}
