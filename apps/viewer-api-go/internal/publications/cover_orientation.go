package publications

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// Only inspect APP1 before the first scan. Missing or invalid metadata leaves
// the decoded JPEG unchanged.
func jpegOrientation(data []byte) int {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return 1
	}
	data = data[2:]
	for len(data) >= 4 && data[0] == 0xff {
		marker := data[1]
		if marker == 0xff {
			data = data[1:]
			continue
		}
		if marker == 0xda || marker == 0xd9 {
			break
		}
		size := int(binary.BigEndian.Uint16(data[2:]))
		data = data[2:]
		if size < 2 || size > len(data) {
			break
		}
		if marker == 0xe1 && bytes.HasPrefix(data[2:size], []byte("Exif\x00\x00")) {
			return exifOrientation(data[8:size])
		}
		data = data[size:]
	}
	return 1
}

// Read only IFD0's single SHORT Orientation tag, never following nested offsets.
func exifOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := order.Uint32(data[4:])
	if offset < 8 || offset > uint32(len(data)-2) {
		return 1
	}
	count := int(order.Uint16(data[offset:]))
	entries := data[offset+2:]
	if count > len(entries)/12 {
		return 1
	}
	for range count {
		if order.Uint16(entries) == 0x112 && order.Uint16(entries[2:]) == 3 && order.Uint32(entries[4:]) == 1 {
			if value := order.Uint16(entries[8:]); value >= 1 && value <= 8 {
				return int(value)
			}
		}
		entries = entries[12:]
	}
	return 1
}

// Map samples back to the original JPEG without a second full-size pixel buffer.
type orientedCover struct {
	image.Image
	orientation int
}

func (c orientedCover) Bounds() image.Rectangle {
	b := c.Image.Bounds()
	if c.orientation >= 5 {
		return image.Rect(0, 0, b.Dy(), b.Dx())
	}
	return b
}

func (c orientedCover) At(x, y int) color.Color {
	b := c.Image.Bounds()
	if c.orientation >= 5 {
		x, y = y, x
	}
	switch c.orientation {
	case 2, 3, 7, 8:
		x = b.Dx() - 1 - x
	}
	switch c.orientation {
	case 3, 4, 6, 7:
		y = b.Dy() - 1 - y
	}
	return c.Image.At(x, y)
}
