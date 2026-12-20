package components

import (
	"errors"
	"fmt"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// Book は読書可能な本のコンポーネント
type Book struct {
	Effort IntPool          // Max=読了に必要な総工数, Current=蓄積した工数
	Skill  *SkillBookEffect // スキル経験値を毎ターン獲得する効果
}

// IsCompleted は読了済みかを返す
func (b *Book) IsCompleted() bool {
	return b.Effort.Current >= b.Effort.Max
}

// CanRead はこの本を読めるかチェックする。読めない場合はエラーを返す。
// エラーは制御用で、プレイヤー向けの文言は呼び出し側が本の情報から現在言語で組み立てる
func (b *Book) CanRead(skills *Skills) error {
	if b.IsCompleted() {
		return errors.New("this book is already read")
	}
	if b.Skill == nil || b.Skill.RequiredLevel <= 0 {
		return nil
	}
	playerLevel := 0
	if skills != nil {
		playerLevel = skills.Level(b.Skill.TargetSkill)
	}
	if playerLevel < b.Skill.RequiredLevel {
		return fmt.Errorf("reading this book requires %s at level %d or higher; current %d",
			b.Skill.TargetSkill, b.Skill.RequiredLevel, playerLevel)
	}
	return nil
}

// SkillBookEffect はスキル経験値を毎ターン獲得する効果
type SkillBookEffect struct {
	TargetSkill   rawschema.SkillId // 経験値を獲得するスキル
	MaxLevel      int               // この本で上げられるスキル上限
	RequiredLevel int               // 読むのに必要なスキルレベル。0なら誰でも読める
}

// ReadingEfficiency は本とプレイヤーのスキルレベル差に基づく経験値効率を倍率で返す（0-100%）
// diff = bookLevel - playerLevel（正=本が難しい）
// 理解不能（diff > maxDifficulty）のときは 0 を返す。呼び出し元は 0 のとき経験値が
// 入らないことを前提に扱うこと（例: GainExpScaled は max(..., 1) で下限1を保証する）。
func ReadingEfficiency(playerLevel, bookLevel int) consts.Percent {
	diff := bookLevel - playerLevel

	const (
		maxDifficulty   = 5  // これ以上難しいと理解できない
		maxEase         = 5  // これ以上易しいと得るものがほぼない
		minEfficiency   = 10 // 易しすぎる場合の最低効率
		hardPenaltyRate = 10 // 難しい側の効率低下率（1レベル差あたり）
		easePenaltyRate = 18 // 易しい側の効率低下率（1レベル差あたり）
	)

	switch {
	case diff > maxDifficulty:
		return 0
	case diff >= 0:
		// 難しい側: 100→50（線形）
		return consts.Percent(100 - diff*hardPenaltyRate)
	case diff >= -maxEase:
		// 易しい側: 100→10（線形）
		return consts.Percent(100 + diff*easePenaltyRate)
	default:
		return minEfficiency
	}
}
