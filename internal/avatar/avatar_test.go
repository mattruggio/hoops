package avatar

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// photo is a JPEG whose top half is red and bottom half is blue, tagged with
// an EXIF orientation.
func photo(t *testing.T, orientation byte) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := range 400 {
		for x := range 400 {
			c := color.RGBA{255, 0, 0, 255}
			if y >= 200 {
				c = color.RGBA{0, 0, 255, 255}
			}
			m.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, m, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00")
	exif = append(exif, orientation, 0, 0, 0, 0, 0, 0)
	out := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(exif) + 2)}, exif...)
	return append(out, buf.Bytes()[2:]...)
}

func TestProcessTurnsPhotosUpright(t *testing.T) {
	// Where the red half should end up, as a point well inside it.
	for orientation, at := range map[byte]image.Point{1: {128, 30}, 3: {128, 226}, 6: {226, 128}, 8: {30, 128}} {
		data, err := Process(photo(t, orientation))
		if err != nil {
			t.Fatal(err)
		}
		m, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if m.Bounds().Dx() != size || m.Bounds().Dy() != size {
			t.Errorf("size = %v, want %d square", m.Bounds(), size)
		}
		if r, _, b, _ := m.At(at.X, at.Y).RGBA(); r < 0xC000 || b > 0x4000 {
			t.Errorf("orientation %d: %v is not red", orientation, at)
		}
	}
}

func TestProcessRejects(t *testing.T) {
	if _, err := Process([]byte("<svg onload=alert(1)>")); !errors.Is(err, ErrFormat) {
		t.Errorf("text: err = %v, want ErrFormat", err)
	}
	// A PNG header claiming 60000 by 60000 pixels.
	bomb := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\xea\x60\x00\x00\xea\x60\x08\x02\x00\x00\x00\x0f\xb0\xe2\x15")
	if _, err := Process(bomb); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge PNG: err = %v, want ErrTooLarge", err)
	}
}
