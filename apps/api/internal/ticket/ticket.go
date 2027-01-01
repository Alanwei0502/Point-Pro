// Package ticket 是出單機要印的內容，以及把它畫成圖片。
//
// 內容和傳送的方式分開：這裡不知道是哪一種出單機，也不知道怎麼送過去。
// 由我們畫成圖片，中文才不受出單機內建的字型限制，每一台印出來也都一樣。
package ticket

import (
	"bytes"
	_ "embed" // 內嵌字型
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Size 是字的大小。
type Size string

// 沒有指定時是一般大小。
const (
	Small Size = "small"
	Large Size = "large"
)

// Line 是單子上的一行，太長會自動換行。
type Line struct {
	Text string `json:"text,omitempty"`
	Size Size   `json:"size,omitempty"`
	// Rule 是一條分隔線，其他欄位不使用。
	Rule bool `json:"rule,omitempty"`
}

// Ticket 是一張單子。
type Ticket struct {
	Lines []Line `json:"lines"`
}

const (
	// 80mm 出單機一行的點數，出單機會照原本的大小印，不縮放。
	width  = 576
	margin = 8
)

// Noto Sans TC Medium，SIL Open Font License 1.1（NotoSansTC-LICENSE.txt）。
// 來源：https://github.com/notofonts/noto-cjk/tree/main/Sans/SubsetOTF/TC
//
//go:embed NotoSansTC-Medium.otf
var fontFile []byte

var typeface = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(fontFile) })

// PNG 畫成黑白圖片。number 印在最下面，重複印出來時才看得出是同一張。
func (t Ticket) PNG(number string) ([]byte, error) {
	f, err := typeface()
	if err != nil {
		return nil, fmt.Errorf("讀取字型失敗：%w", err)
	}
	type row struct {
		text string
		face font.Face
		rule bool
	}
	faces := map[Size]font.Face{}
	for size, pixels := range map[Size]float64{Small: 24, "": 34, Large: 60} {
		// 72 DPI 時，字的點數就是像素。
		if faces[size], err = opentype.NewFace(f, &opentype.FaceOptions{Size: pixels, DPI: 72, Hinting: font.HintingFull}); err != nil {
			return nil, fmt.Errorf("建立字型失敗：%w", err)
		}
	}
	var rows []row
	for _, l := range append(t.Lines[:len(t.Lines):len(t.Lines)], Line{Rule: true}, Line{Text: "編號 " + number, Size: Small}) {
		if l.Rule {
			rows = append(rows, row{rule: true})
			continue
		}
		face, ok := faces[l.Size]
		if !ok {
			return nil, fmt.Errorf("沒有 %q 這種大小", l.Size)
		}
		for _, text := range wrap(face, l.Text) {
			rows = append(rows, row{text: text, face: face})
		}
	}

	const ruleHeight = 24
	height := 2 * margin
	for _, r := range rows {
		if r.rule {
			height += ruleHeight
		} else {
			height += r.face.Metrics().Height.Ceil()
		}
	}
	gray := image.NewGray(image.Rect(0, 0, width, height))
	draw.Draw(gray, gray.Bounds(), image.White, image.Point{}, draw.Src)
	y := margin
	for _, r := range rows {
		if r.rule {
			line := image.Rect(margin, y+ruleHeight/2-1, width-margin, y+ruleHeight/2+1)
			draw.Draw(gray, line, image.Black, image.Point{}, draw.Src)
			y += ruleHeight
			continue
		}
		m := r.face.Metrics()
		pen := font.Drawer{Dst: gray, Src: image.Black, Face: r.face, Dot: fixed.P(margin, y+m.Ascent.Ceil())}
		pen.DrawString(r.text)
		y += m.Height.Ceil()
	}

	// 出單機只有印或不印。自己先轉成黑白，邊緣才不會被它用網點模擬灰色而變模糊。
	mono := image.NewPaletted(gray.Bounds(), color.Palette{color.White, color.Black})
	for i, v := range gray.Pix {
		if v < 128 {
			mono.Pix[i] = 1
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, mono); err != nil {
		return nil, fmt.Errorf("轉成 PNG 失敗：%w", err)
	}
	return out.Bytes(), nil
}

// wrap 把超過寬度的文字切成好幾行。中文沒有空格，所以一個字一個字算。
func wrap(face font.Face, text string) []string {
	const limit = width - 2*margin
	var lines []string
	line := ""
	for _, r := range text {
		if line != "" && font.MeasureString(face, line+string(r)).Ceil() > limit {
			lines, line = append(lines, line), ""
		}
		line += string(r)
	}
	return append(lines, line)
}
