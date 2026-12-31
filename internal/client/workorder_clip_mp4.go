package client

import (
	"encoding/binary"
	"errors"
)

// Local admission is intentionally narrower than decoding. Reject obvious audio, multiple
// tracks, fragmented files and unknown clocks before transfer. The server still scans,
// decodes, re-encodes and checks the result independently.
var invalidSilentClip = errors.New("expected one silent H.264 or HEVC track in a streamable MP4 up to ten seconds")

func walkClipBoxes(data []byte, visit func(string, []byte) bool) bool {
	for n := 0; len(data) > 0; n++ {
		if n >= 1024 || len(data) < 8 {
			return false
		}
		size, offset := uint64(binary.BigEndian.Uint32(data)), 8
		if size == 1 {
			if len(data) < 16 {
				return false
			}
			size, offset = binary.BigEndian.Uint64(data[8:]), 16
		}
		if size < uint64(offset) || size > uint64(len(data)) {
			return false
		}
		if !visit(string(data[4:8]), data[offset:int(size)]) {
			return false
		}
		data = data[int(size):]
	}
	return true
}

func clipChild(data []byte, name string) []byte {
	var child []byte
	if !walkClipBoxes(data, func(kind string, body []byte) bool {
		if kind == name {
			if child != nil || len(body) == 0 {
				return false
			}
			child = body
		}
		return true
	}) {
		return nil
	}
	return child
}

func clipClockValid(header []byte) bool {
	if len(header) < 20 {
		return false
	}
	var scale, duration uint64
	switch header[0] {
	case 0:
		scale = uint64(binary.BigEndian.Uint32(header[12:]))
		duration = uint64(binary.BigEndian.Uint32(header[16:]))
	case 1:
		if len(header) < 32 {
			return false
		}
		scale = uint64(binary.BigEndian.Uint32(header[20:]))
		duration = binary.BigEndian.Uint64(header[24:])
	default:
		return false
	}
	return scale > 0 && duration > 0 && duration <= 10*scale
}

func checkSilentClip(data []byte) error {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return invalidSilentClip
	}
	var movie []byte
	hasMedia := false
	if !walkClipBoxes(data, func(kind string, body []byte) bool {
		switch kind {
		case "moov":
			if movie != nil || len(body) == 0 {
				return false
			}
			movie = body
		case "moof":
			return false
		case "mdat":
			if movie == nil || len(body) == 0 {
				return false
			}
			hasMedia = true
		}
		return true
	}) || !hasMedia || !clipClockValid(clipChild(movie, "mvhd")) {
		return invalidSilentClip
	}
	media := clipChild(clipChild(movie, "trak"), "mdia")
	handler := clipChild(media, "hdlr")
	if len(handler) < 12 || string(handler[8:12]) != "vide" || !clipClockValid(clipChild(media, "mdhd")) {
		return invalidSilentClip
	}
	descriptions := clipChild(clipChild(clipChild(media, "minf"), "stbl"), "stsd")
	if len(descriptions) < 16 || binary.BigEndian.Uint32(descriptions[4:]) != 1 {
		return invalidSilentClip
	}
	switch string(descriptions[12:16]) {
	case "avc1", "avc3", "hev1", "hvc1":
		return nil
	}
	return invalidSilentClip
}
