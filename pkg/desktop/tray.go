// Package desktop provides native resident menus without a GUI toolkit dependency.
package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

type Item struct {
	Title                        string
	Action                       func()
	Disabled, Checked, Separator bool
	Children                     []Item
	Image                        []byte
}
type State struct {
	Title, Tooltip string
	Items          []Item
}
type Tray interface {
	Update(State)
	Close()
}

// QuotaImage paints ten fixed cells; missing data is never shown as zero usage.
func QuotaImage(remaining float64, available, weekly bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 140, 14))
	active := color.RGBA{40, 130, 230, 255}
	if weekly {
		active = color.RGBA{45, 170, 90, 255}
	}
	filled := int(math.Ceil(math.Max(0, math.Min(100, remaining)) / 10))
	for cell := 0; cell < 10; cell++ {
		for y := 2; y < 12; y++ {
			for x := cell*14 + 1; x < cell*14+11; x++ {
				if !available && x > cell*14+1 && x < cell*14+10 && y > 2 && y < 11 {
					continue
				}
				c := color.RGBA{150, 150, 150, 255}
				if available && cell < filled {
					c = active
				}
				img.SetRGBA(x, y, c)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
