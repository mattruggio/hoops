// Package avatar turns an uploaded photo into a small square JPEG.
package avatar

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	size      = 256
	maxPixels = 50_000_000
)

var (
	ErrFormat   = errors.New("avatar: not a JPEG, PNG, or WebP image")
	ErrTooLarge = errors.New("avatar: too many pixels")
)

// Decoding a phone photo takes a lot of memory, so do one at a time.
var decoding sync.Mutex

// Process center-crops, turns upright, and shrinks the photo. Re-encoding
// also drops its metadata, such as where it was taken.
func Process(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, ErrFormat
	}
	if cfg.Width > maxPixels/cfg.Height {
		return nil, ErrTooLarge
	}
	decoding.Lock()
	defer decoding.Unlock()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}

	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, side, side).Add(b.Min).Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
	small := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(small, small.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(small, small.Bounds(), src, crop, draw.Over, nil)
	if format == "jpeg" {
		small = upright(small, orientation(data))
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, small, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// upright undoes an EXIF orientation (2 to 8) on a square image.
func upright(src *image.RGBA, orientation int) *image.RGBA {
	const n = size - 1
	from := map[int]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return n - x, y },
		3: func(x, y int) (int, int) { return n - x, n - y },
		4: func(x, y int) (int, int) { return x, n - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return y, n - x },
		7: func(x, y int) (int, int) { return n - y, n - x },
		8: func(x, y int) (int, int) { return n - y, x },
	}[orientation]
	if from == nil {
		return src
	}
	dst := image.NewRGBA(src.Bounds())
	for y := range size {
		for x := range size {
			sx, sy := from(x, y)
			dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return dst
}

// orientation reads the EXIF orientation tag of a JPEG, which is how phones
// record that they were held sideways. It returns 1 (upright) without one.
func orientation(data []byte) int {
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker, n := data[i+1], int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xDA || n < 2 || i+2+n > len(data) {
			break
		}
		if segment := data[i+4 : i+2+n]; marker == 0xE1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
		i += 2 + n
	}
	return 1
}

func tiffOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	ifd := int64(order.Uint32(tiff[4:]))
	if ifd+2 > int64(len(tiff)) {
		return 1
	}
	entries := tiff[ifd+2:]
	for range order.Uint16(tiff[ifd:]) {
		if len(entries) < 12 {
			break
		}
		if order.Uint16(entries) == 0x0112 {
			return int(order.Uint16(entries[8:]))
		}
		entries = entries[12:]
	}
	return 1
}
