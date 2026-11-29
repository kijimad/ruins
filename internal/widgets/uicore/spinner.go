package uicore

import (
	"image"
	"image/color"
	"math"
)

// Spinner は点の輪で待っていることを示す部品。与えられた矩形の中央に Dots 個の四角の点を円に並べ、
// Step 番目の点を一番明るく、回る向きの後ろの点ほど暗く描く。点は真上から時計回りに並ぶ。
// Step を1ずつ進めると点が時計回りに回る。進め方は呼ぶ側が決める
type Spinner struct {
	base
	Step    int
	Dots    int
	DotSize int
	Color   color.RGBA
}

// Layout は Widget を満たす。
func (s *Spinner) Layout(r image.Rectangle) { s.rect = r }

// Draw は Widget を満たす。点の輪が矩形に収まるよう、半径は短い辺の半分から点の大きさの半分を引く
func (s *Spinner) Draw(cv Canvas) {
	if s.Dots <= 0 {
		return
	}
	c := image.Pt((s.rect.Min.X+s.rect.Max.X)/2, (s.rect.Min.Y+s.rect.Max.Y)/2)
	radius := float64(min(s.rect.Dx(), s.rect.Dy())/2 - s.DotSize/2)
	head := ((s.Step % s.Dots) + s.Dots) % s.Dots
	for i := range s.Dots {
		a := 2*math.Pi*float64(i)/float64(s.Dots) - math.Pi/2
		p := c.Add(image.Pt(int(math.Round(radius*math.Cos(a))), int(math.Round(radius*math.Sin(a)))))
		half := s.DotSize / 2
		age := (head - i + s.Dots) % s.Dots
		cv.FillRect(image.Rect(p.X-half, p.Y-half, p.X-half+s.DotSize, p.Y-half+s.DotSize), dimmed(s.Color, 1-float64(age)/float64(s.Dots)), RectOptions{})
	}
}

// Children は Widget を満たす。子は持たない。
func (s *Spinner) Children() []Widget { return nil }

// dimmed は乗算済みアルファの色を f の割合に薄める
func dimmed(c color.RGBA, f float64) color.RGBA {
	scale := func(v uint8) uint8 { return uint8(math.Round(float64(v) * f)) }
	return color.RGBA{R: scale(c.R), G: scale(c.G), B: scale(c.B), A: scale(c.A)}
}
