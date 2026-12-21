package states

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// reloadRaws は load で raw を読み直して raw と定義の束を入れ替え、地上にいれば帯を raw の生成の調整値で同じ位置のまま作り直す。
// 読めないか検査で落ちたら何も変えず、理由はログに出す。行を消すか id を変えて読み直すと、その id を持つ既にある実体を引いたときにエラーで止まる
func (st *DungeonState) reloadRaws(world w.World, load func() (rawschema.Raws, error)) error {
	rw, err := load()
	var defs raw.Defs
	if err == nil {
		defs, err = raw.NewDefs(rw)
	}
	var params gc.GenParams
	if err == nil {
		// 作り直しで落ちると raw を入れ替えたあとに止まるので、入れ替える前に検査する
		params = overworld.DefaultGenParams(rw)
		err = overworld.ValidateGenParams(params)
	}
	if err != nil {
		// 理由の文は TOML の断片を含み、マークアップとして読むと panic しうるのでゲームのログに出さない
		logger.New(logger.CategoryWorld).Error("failed to reload raw.toml", "error", err.Error())
		gamelog.New(query.GetGameLog(world)).Markup(untranslated("Failed to reload raw.toml. See the log for the reason.")).Log()
		return nil
	}
	world.Resources.RawMaster = rw
	world.Resources.Defs = defs
	gamelog.New(query.GetGameLog(world)).Markup(untranslated("Reloaded raw.toml.")).Log()
	if st.driver == nil || !query.IsOnOverworld(world) {
		gamelog.New(query.GetGameLog(world)).Markup(untranslated("Generation params take effect when reloaded on the overworld.")).Log()
		return nil
	}
	if err := st.driver.Regenerate(world, params); err != nil {
		return err
	}
	return world.Schedule.Run(world, w.PassRefocus)
}
