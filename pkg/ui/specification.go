//go:build darwin || linux || windows

package ui

import (
	"embed"
	"encoding/binary"
	"github.com/gogpu/gg/text/emoji"
	"image"
	"image/color"
	"image/draw"
	"os"
	"strings"
	"sync"

	ggtext "github.com/gogpu/gg/text"

	"github.com/gogpu/ui/geometry"
	p "github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed spec/*.md
var specificationFiles embed.FS

// A small Markdown preview renderer for the sample documents. The backing
// Markdown stays editable independently of presentation; it is not a full editor.
type specificationDocument struct {
	*p.BoxWidget
	source     string
	dark       bool
	rendered   *image.RGBA
	width      int
	fixedWidth int
}

func (b *preview) specDocument() widget.Widget {
	names := []string{"overview", "tasks", "interface"}
	var data []byte
	if b.store == nil {
		data, _ = specificationFiles.ReadFile("spec/" + names[b.page] + ".md")
	} else if b.page < len(b.sections) {
		data = []byte(b.sections[b.page].Body)
	}
	var blocks []widget.Widget
	for _, block := range specificationBlocks(string(data)) {
		document := &specificationDocument{BoxWidget: p.Box(), source: block, dark: b.dark}
		if strings.HasPrefix(block, "|") {
			columns := len(strings.Split(strings.Trim(strings.SplitN(block, "\n", 2)[0], "|"), "|"))
			document.fixedWidth = columns*170 + 16
			document.rendered = renderSpecification(block, document.fixedWidth, b.dark)
			document.width = document.fixedWidth
			height := float32(document.rendered.Bounds().Dy() + 16)
			blocks = append(blocks, p.Box(newTableScroll(document)).Height(height))
		} else {
			blocks = append(blocks, document)
		}
	}
	return p.VBox(blocks...).Gap(4)
}

// Keep table scrolling local; prose continues to wrap to the pane width.
func specificationBlocks(source string) []string {
	var blocks []string
	var lines []string
	table := false
	for _, line := range strings.Split(source, "\n") {
		isTable := strings.HasPrefix(line, "|")
		if len(lines) > 0 && isTable != table {
			block := strings.TrimSpace(strings.Join(lines, "\n"))
			if block != "" {
				blocks = append(blocks, block)
			}
			lines = nil
		}
		table = isTable
		lines = append(lines, line)
	}
	if block := strings.TrimSpace(strings.Join(lines, "\n")); block != "" {
		blocks = append(blocks, block)
	}
	return blocks
}
func (w *specificationDocument) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	width := w.fixedWidth
	if width == 0 {
		width = max(240, int(constraints.MaxWidth))
	}
	if w.rendered == nil || width != w.width {
		w.rendered = renderSpecification(w.source, width, w.dark)
		w.width = width
	}
	size := constraints.Constrain(geometry.Sz(float32(width), float32(w.rendered.Bounds().Dy())))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}
func (w *specificationDocument) Draw(_ widget.Context, c widget.Canvas) {
	if w.rendered != nil {
		c.PushClip(w.Bounds())
		c.DrawImage(w.rendered, w.Bounds().Min)
		c.PopClip()
	}
}

var emojiOnce sync.Once
var emojiFont *ggtext.FontSource
var emojiBitmaps *emoji.SBIXParser

func specEmoji(r rune, size int) image.Image {
	emojiOnce.Do(func() {
		data, err := os.ReadFile("/System/Library/Fonts/Apple Color Emoji.ttc")
		if err != nil {
			return
		}
		emojiFont, err = ggtext.NewFontSource(data)
		if err != nil {
			return
		}
		offset := int(binary.BigEndian.Uint32(data[12:16]))
		count := int(binary.BigEndian.Uint16(data[offset+4 : offset+6]))
		var sbix []byte
		var glyphs uint16
		for i := 0; i < count; i++ {
			record := data[offset+12+i*16 : offset+28+i*16]
			start, length := int(binary.BigEndian.Uint32(record[8:12])), int(binary.BigEndian.Uint32(record[12:16]))
			switch string(record[:4]) {
			case "sbix":
				sbix = data[start : start+length]
			case "maxp":
				glyphs = binary.BigEndian.Uint16(data[start+4 : start+6])
			}
		}
		if sbix != nil {
			emojiBitmaps, _ = emoji.NewSBIXParser(sbix, glyphs)
		}
	})
	if emojiFont == nil || emojiBitmaps == nil {
		return nil
	}
	glyph, err := emojiBitmaps.GetGlyph(int(emojiFont.Parsed().GlyphIndex(r)), emojiBitmaps.BestStrikeForPPEM(uint16(size)))
	if err != nil {
		return nil
	}
	img, err := glyph.Decode()
	if err != nil {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}
func renderSpecification(source string, width int, dark bool) *image.RGBA {
	height := 128
	for _, line := range strings.Split(source, "\n") {
		height += 80 + (len([]rune(line))*32/max(1, width-32)+1)*40
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	fg, bg, panel, border := color.RGBA{35, 39, 45, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{240, 243, 247, 255}, color.RGBA{208, 215, 224, 255}
	if dark {
		fg = color.RGBA{230, 234, 240, 255}
		bg = color.RGBA{32, 32, 32, 255}
		panel = color.RGBA{46, 49, 54, 255}
		border = color.RGBA{80, 87, 98, 255}
	}
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	faces := map[string]font.Face{}
	defer func() {
		for _, f := range faces {
			f.Close()
		}
	}()
	face := func(style string, size int) font.Face {
		key := style + string(rune(size))
		if f := faces[key]; f != nil {
			return f
		}
		data := goregular.TTF
		switch style {
		case "b":
			data = gobold.TTF
		case "i":
			data = goitalic.TTF
		case "bi":
			data = gobolditalic.TTF
		case "code":
			data = gomono.TTF
		}
		parsed, _ := opentype.Parse(data)
		f, _ := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		faces[key] = f
		return f
	}
	// Word wrapping retains emphasis across line breaks.
	inline := func(s string, x, y, right, size int, heading bool) int {
		start := x
		bold, italic, code := heading, false, false
		for len(s) > 0 {
			if strings.HasPrefix(s, "**") {
				bold = !bold
				s = s[2:]
				continue
			}
			if s[0] == '*' {
				italic = !italic
				s = s[1:]
				continue
			}
			if s[0] == '`' {
				code = !code
				s = s[1:]
				continue
			}
			n := strings.IndexAny(s, " *`")
			if n < 0 {
				n = len(s)
			}
			if n == 0 {
				n = 1
			}
			word := s[:n]
			s = s[n:]
			style := ""
			if bold {
				style = "b"
			}
			if italic {
				style += "i"
			}
			if code {
				style = "code"
			}
			f := face(style, size)
			advance := font.MeasureString(f, word).Ceil()
			runes := []rune(word)
			var emoji image.Image
			if len(runes) == 1 && runes[0] > 0x2000 {
				emoji = specEmoji(runes[0], size+3)
				if emoji != nil {
					advance = size + 5
				}
			}
			if x+advance > right && x > start {
				x = start
				y += size + 8
				if word == " " {
					continue
				}
			}
			if emoji != nil {
				draw.Draw(dst, image.Rect(x, y, x+size+3, y+size+3), emoji, image.Point{}, draw.Over)
			} else {
				if code {
					draw.Draw(dst, image.Rect(x, y-1, x+advance, y+size+4), image.NewUniform(panel), image.Point{}, draw.Src)
				}
				d := font.Drawer{Dst: dst, Src: image.NewUniform(fg), Face: f, Dot: fixed.P(x, y+size)}
				d.DrawString(word)
			}
			x += advance
		}
		return y + size + 8
	}
	y := 8
	tableRow := 0
	for _, line := range strings.Split(source, "\n") {
		if line == "" {
			y += 9
			tableRow = 0
			continue
		}
		if strings.HasPrefix(line, "|") {
			if strings.Contains(line, "---") {
				continue
			}
			cells := strings.Split(strings.Trim(line, "|"), "|")
			cw := (width - 16) / len(cells)
			height := 34
			// Measure wrapping by rendering cells, then paint borders below the text.
			for i, cell := range cells {
				x := 8 + i*cw
				if tableRow%2 == 0 {
					draw.Draw(dst, image.Rect(x, y, x+cw, y+height), image.NewUniform(panel), image.Point{}, draw.Src)
				}
				bottom := inline(strings.TrimSpace(cell), x+7, y+5, x+cw-7, 12, tableRow == 0)
				height = max(height, bottom-y+5)
			}
			for i := 0; i <= len(cells); i++ {
				x := 8 + i*cw
				draw.Draw(dst, image.Rect(x, y, x+1, y+height), image.NewUniform(border), image.Point{}, draw.Src)
			}
			draw.Draw(dst, image.Rect(8, y, width-8, y+1), image.NewUniform(border), image.Point{}, draw.Src)
			draw.Draw(dst, image.Rect(8, y+height-1, width-8, y+height), image.NewUniform(border), image.Point{}, draw.Src)
			y += height
			tableRow++
			continue
		}
		size := 13
		bold := false
		x := 10
		if strings.HasPrefix(line, "# ") {
			line = line[2:]
			size = 23
			bold = true
			y += 4
		} else if strings.HasPrefix(line, "## ") {
			line = line[3:]
			size = 17
			bold = true
			y += 10
		}
		if strings.HasPrefix(line, "> ") {
			line = line[2:]
			x = 22
			draw.Draw(dst, image.Rect(10, y, 13, y+42), image.NewUniform(border), image.Point{}, draw.Src)
		}
		if strings.HasPrefix(line, "- ") {
			line = "• " + line[2:]
		}
		y = inline(line, x, y, width-10, size, bold) + 3
	}
	result := image.NewRGBA(image.Rect(0, 0, width, y+15))
	draw.Draw(result, result.Bounds(), dst, image.Point{}, draw.Src)
	return result
}
