package rawschema

// HasShape は置物の形が shape かを返す。形を省いた置物はどの shape でもない
func (s SpriteRender) HasShape(shape SpriteShape) bool {
	return s.Shape != nil && *s.Shape == shape
}
