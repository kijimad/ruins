package gameaction

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// RequirementCheck は要る物ごとに、actor が今どれだけ満たしているかを並べた結果。作れるか直せるかの判定と、
// 足りない物の表示が同じこの値を見るので、ゲートと表示がずれない
type RequirementCheck struct {
	Inputs []InputCheck
	Tools  []ToolCheck
	Skills []SkillCheck
}

// InputCheck は材料1つの、使う量 Need と手持ちの量 Owned
type InputCheck struct {
	ID    rawschema.ItemId
	Need  int
	Owned int
	name  i18n.Msgid
}

// Met は手持ちが使う量に届くかを返す
func (c InputCheck) Met() bool { return c.Owned >= c.Need }

// ToolCheck は道具1つの、要る段と手の届く範囲の一番高い段 Have
type ToolCheck struct {
	gc.ToolRequirement

	Have int
	name i18n.Msgid
}

// Met は手の届く道具の段が要る段に届くかを返す
func (c ToolCheck) Met() bool { return c.Have >= c.Grade }

// SkillCheck は知識1つの、要る値とスキルの今の値 Have
type SkillCheck struct {
	gc.SkillRequirement

	Have int
	name i18n.Msgid
}

// Met はスキルの値が要る値に届くかを返す
func (c SkillCheck) Met() bool { return c.Have >= c.Level }

// Met は要る物がすべて満たされているかを返す
func (c RequirementCheck) Met() bool {
	for _, in := range c.Inputs {
		if !in.Met() {
			return false
		}
	}
	for _, t := range c.Tools {
		if !t.Met() {
			return false
		}
	}
	for _, s := range c.Skills {
		if !s.Met() {
			return false
		}
	}
	return true
}

// RequirementLine は要る物1つの表示。Label は名前と、今の量と要る量
type RequirementLine struct {
	Label string
	Met   bool
}

// Lines は要る物を、材料、道具、知識の順に1行ずつ返す。名前は world の言語で訳す
func (c RequirementCheck) Lines(world w.World) []RequirementLine {
	label := func(name i18n.Msgid, have, need int) string {
		return fmt.Sprintf("%s %d/%d", query.T(world, name), have, need)
	}
	out := make([]RequirementLine, 0, len(c.Inputs)+len(c.Tools)+len(c.Skills))
	for _, in := range c.Inputs {
		out = append(out, RequirementLine{Label: label(in.name, in.Owned, in.Need), Met: in.Met()})
	}
	for _, t := range c.Tools {
		out = append(out, RequirementLine{Label: label(t.name, t.Have, t.Grade), Met: t.Met()})
	}
	for _, s := range c.Skills {
		out = append(out, RequirementLine{Label: label(s.name, s.Have, s.Level), Met: s.Met()})
	}
	return out
}

// CheckRequirements は actor の手持ちと、手の届く道具の段 grades と、スキルの値で、要る物 req を確かめる。
// 材料の使う量はクラフトの倍率 CraftCost 込みで、consumeRequirements が使う量と同じにする。
// grades は要る物によらないので、呼び出し側が query.ToolGradesInReach で1回だけ集めて渡す
func CheckRequirements(world w.World, actor ecs.Entity, req gc.Requirements, grades map[rawschema.ToolCategoryId]int) RequirementCheck {
	raws := world.Resources.RawMaster
	craftCostPct, _ := craftMods(world, actor)
	var out RequirementCheck
	for _, in := range req.Inputs {
		owned := 0
		if entity, found := query.FindStackInInventory(world, actor, in.ID); found {
			owned = query.GetEntityCount(world, entity)
		}
		c := InputCheck{ID: in.ID, Need: craftConsumedAmount(craftCostPct, in.Amount), Owned: owned}
		c.name = raw.ItemName(raws, in.ID)
		out.Inputs = append(out.Inputs, c)
	}
	for _, t := range req.Tools {
		c := ToolCheck{ToolRequirement: t, Have: grades[t.Category]}
		c.name = raw.ToolCategoryName(raws, t.Category)
		out.Tools = append(out.Tools, c)
	}
	for _, s := range req.Skills {
		have := 0
		if world.Components.Skills.Has(actor) {
			have = world.Components.Skills.Get(actor).Level(s.ID)
		}
		c := SkillCheck{SkillRequirement: s, Have: have}
		c.name = world.Resources.SkillDefs.Name(s.ID)
		out.Skills = append(out.Skills, c)
	}
	return out
}

// consumeRequirements は check の材料を、確かめたときの使う量だけ actor のバックパックから引く
func consumeRequirements(world w.World, actor ecs.Entity, check RequirementCheck) error {
	for _, in := range check.Inputs {
		if err := lifecycle.ChangeStackCount(world, actor, in.ID, -in.Need); err != nil {
			return err
		}
	}
	return nil
}
