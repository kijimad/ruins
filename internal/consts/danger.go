package consts

// Danger は生成の危険度。1 始まりで大きいほど厳しく、北進度と何日目かから決まる難易度軸。
// 敵・アイテムを minDanger/maxDanger 帯で絞る。日数や深度など他の int と型で区別する。
type Danger int

// MinDanger は一番浅い所と初日の危険度
const MinDanger Danger = 1

// dangerChunksPerLevel は危険度が1段上がる北進チャンク数。値は暫定で、実プレイの伸びを測って振り直す。
const dangerChunksPerLevel = 3

// DangerLevelForDepth は北へ chunksNorth 進んだ場所の危険度を返す純関数。空間の難易度勾配。
// world を引かず座標で決めるので生成の再訪一致を壊さない。日数版 query.DangerLevelForDay と対をなす。
func DangerLevelForDepth(chunksNorth Chunk) Danger {
	if chunksNorth < 0 {
		chunksNorth = 0
	}
	return MinDanger + Danger(chunksNorth)/dangerChunksPerLevel
}

// MinDepthForDanger は危険度 d になる一番浅い北の深さを返す。DangerLevelForDepth の逆向き
func MinDepthForDanger(d Danger) Chunk {
	if d <= MinDanger {
		return 0
	}
	return Chunk(d-MinDanger) * dangerChunksPerLevel
}
