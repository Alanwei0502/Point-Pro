package ticket_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"rsc.io/qr"

	"github.com/Alanwei0502/takotable/apps/api/internal/ticket"
)

func draw(t *testing.T, lines ...ticket.Line) image.Image {
	t.Helper()
	raw, err := ticket.Ticket{Lines: lines}.PNG("A1B2C3")
	if err != nil {
		t.Fatal(err)
	}
	// 超過 512 KB，大多數的機種會拒絕。
	if len(raw) > 512<<10 {
		t.Errorf("圖片有 %d bytes，超過出單機的上限", len(raw))
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPNG(t *testing.T) {
	t.Run("寬度是 80mm 出單機的點數，而且只有黑白", func(t *testing.T) {
		img := draw(t, ticket.Line{Text: "桌位 A1", Size: ticket.Large}, ticket.Line{Rule: true}, ticket.Line{Text: "牛肉麵 × 2"})
		if got := img.Bounds().Dx(); got != 576 {
			t.Errorf("預期寬 576 點，實際 %d", got)
		}
		if p, ok := img.ColorModel().(color.Palette); !ok || len(p) != 2 {
			t.Errorf("預期只有兩種顏色，實際 %v", img.ColorModel())
		}
	})

	t.Run("中文字畫得出來，不是同一個方框", func(t *testing.T) {
		a, b := draw(t, ticket.Line{Text: "麵"}), draw(t, ticket.Line{Text: "飯"})
		if bytes.Equal(a.(*image.Paletted).Pix, b.(*image.Paletted).Pix) {
			t.Error("兩個不同的字畫出來相同，字型裡可能沒有中文")
		}
	})

	t.Run("太長的品名會換行，不會被切掉", func(t *testing.T) {
		one := draw(t, ticket.Line{Text: "麵", Size: ticket.Large}).Bounds().Dy()
		long := draw(t, ticket.Line{Text: strings.Repeat("麵", 20), Size: ticket.Large}).(*image.Paletted)
		if long.Bounds().Dy() <= one {
			t.Errorf("預期比一行的 %d 高，實際 %d", one, long.Bounds().Dy())
		}
		for y := range long.Rect.Dy() {
			if long.ColorIndexAt(575, y) == 1 {
				t.Fatalf("第 %d 列印到紙的最右邊，字可能被切掉", y)
			}
		}
	})

	t.Run("同樣的內容、不同的編號，圖片不同", func(t *testing.T) {
		one := ticket.Ticket{Lines: []ticket.Line{{Text: "麵"}}}
		a, _ := one.PNG("AAAAAA")
		b, _ := one.PNG("BBBBBB")
		if bytes.Equal(a, b) {
			t.Error("編號沒有印出來")
		}
	})

	t.Run("不認得的大小", func(t *testing.T) {
		if _, err := (ticket.Ticket{Lines: []ticket.Line{{Text: "x", Size: "huge"}}}).PNG("A"); err == nil {
			t.Error("預期失敗")
		}
	})
}

func TestRight(t *testing.T) {
	// ink 是這一行文字在 x 範圍內印了幾點。
	ink := func(img image.Image, from, to int) int {
		p, n := img.(*image.Paletted), 0
		for y := range p.Rect.Dy() {
			for x := from; x < to; x++ {
				if p.ColorIndexAt(x, y) == 1 {
					n++
				}
			}
		}
		return n
	}
	plain, priced := draw(t, ticket.Line{Text: "麵"}), draw(t, ticket.Line{Text: "麵", Right: "$1,234"})
	if ink(priced, 450, 576) <= ink(plain, 450, 576) {
		t.Error("金額要印在最右邊")
	}
	if priced.Bounds() != plain.Bounds() {
		t.Error("金額要和品名在同一行")
	}

	// 品名剛好佔滿一行：有金額時要提早換行，兩個才不會疊在一起。
	full := strings.Repeat("麵", 16)
	alone, both := draw(t, ticket.Line{Text: full}), draw(t, ticket.Line{Text: full, Right: "$1,234"})
	if both.Bounds().Dy() <= alone.Bounds().Dy() {
		t.Error("品名太長時要換行，留位置給金額")
	}
}

func TestBlank(t *testing.T) {
	raw, err := ticket.Blank()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := img.(*image.Paletted)
	if p.Rect.Dx() != 576 || p.Rect.Dy() > 10 || bytes.Contains(p.Pix, []byte{1}) {
		t.Errorf("只開錢櫃時只能是很窄的空白：%v", p.Rect)
	}
}

func TestQR(t *testing.T) {
	link := "https://sushi-go.takotable.example.com/o/" + strings.Repeat("aZ09-_", 11)
	t.Run("畫出來的每一格都和內容相同，四周留白", func(t *testing.T) {
		img := draw(t, ticket.Line{QR: link}).(*image.Paletted)
		code, err := qr.Encode(link, qr.M)
		if err != nil {
			t.Fatal(err)
		}
		const margin = 8
		dot := 400 / (code.Size + 8)
		left, top := (576-code.Size*dot)/2, margin+4*dot
		for row := -4; row < code.Size+4; row++ {
			for col := -4; col < code.Size+4; col++ {
				black := img.ColorIndexAt(left+col*dot+dot/2, top+row*dot+dot/2) == 1
				if black != code.Black(col, row) {
					t.Fatalf("第 %d 列第 %d 格不正確", row, col)
				}
			}
		}
	})

	t.Run("太長時回報錯誤，不會印出掃不到的圖", func(t *testing.T) {
		if _, err := (ticket.Ticket{Lines: []ticket.Line{{QR: strings.Repeat("長", 1000)}}}).PNG("A1B2C3"); err == nil {
			t.Error("預期回報錯誤")
		}
	})
}
