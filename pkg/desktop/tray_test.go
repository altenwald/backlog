package desktop

import (
	"bytes"
	"image/png"
	"testing"
)

func TestQuotaImageDistinguishesMissingExhaustedAndAvailable(t *testing.T) {
	missing := QuotaImage(0, false, false)
	zero := QuotaImage(0, true, false)
	full := QuotaImage(100, true, false)
	if bytes.Equal(missing, zero) || bytes.Equal(zero, full) {
		t.Fatal("quota states must be visually distinct")
	}
	for _, data := range [][]byte{missing, zero, full} {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 140 || img.Bounds().Dy() != 14 {
			t.Fatal("quota bars changed size")
		}
	}
}
