package uicore

import (
	"image"
	"image/color"
	"math"
)

// Spinner は進み具合を数えられない待ちを表す。与えられた矩形の中央に点を円に並べ、Lit 番目の点だけを明るく描く。
// どの点を明るくするかは呼ぶ側が時間から決めて渡すので、Spinner は時間を知らない
type Spinner struct {
	base
	// Dots は円に並べる点の数。Lit は明るくする点の番号で、Dots で割った余りを使う
	Dots int
	Lit  int
	// Dot は点の一辺の画素
	Dot int
	// LitColor と DimColor は明るい点とほかの点の色。Outline は点の縁の色で、明るい背景の上でも点の形を出す
	LitColor color.RGBA
	DimColor color.RGBA
	Outline  color.RGBA
}

// Layout は Widget を満たす。
func (s *Spinner) Layout(r image.Rectangle) { s.rect = r }

// Draw は Widget を満たす。点は矩形に内接する円の上に、真上から時計回りに並べる
func (s *Spinner) Draw(cv Canvas) {
	if s.Dots <= 0 {
		return
	}
	c := image.Pt((s.rect.Min.X+s.rect.Max.X)/2, (s.rect.Min.Y+s.rect.Max.Y)/2)
	radius := float64(min(s.rect.Dx(), s.rect.Dy())-s.Dot) / 2
	lit := ((s.Lit % s.Dots) + s.Dots) % s.Dots
	for i := range s.Dots {
		angle := 2 * math.Pi * float64(i) / float64(s.Dots)
		x := c.X + int(math.Round(radius*math.Sin(angle))) - s.Dot/2
		y := c.Y - int(math.Round(radius*math.Cos(angle))) - s.Dot/2
		dot := image.Rect(x, y, x+s.Dot, y+s.Dot)
		fill := s.DimColor
		if i == lit {
			fill = s.LitColor
		}
		cv.FillRect(dot.Inset(-1), s.Outline, RectOptions{})
		cv.FillRect(dot, fill, RectOptions{})
	}
}

// Children は Widget を満たす。子は持たない。
func (s *Spinner) Children() []Widget { return nil }
