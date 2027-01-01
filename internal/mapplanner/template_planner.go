package mapplanner

import (
	"errors"
	"fmt"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// errUndefinedCellTerrain はテンプレートのセルに地形が無いときに返す
var errUndefinedCellTerrain = errors.New("cell terrain is undefined")

// TemplatePlanner はテンプレートベースのマップ生成プランナー。
// 解決済みセル配列を使って地形・Props・NPCを配置する
type TemplatePlanner struct {
	Template    *maptemplate.ChunkTemplate
	ResolvedMap [][]maptemplate.MapCell
}

// NewTemplatePlanner はTemplatePlannerを生成する
func NewTemplatePlanner(template *maptemplate.ChunkTemplate, resolvedMap [][]maptemplate.MapCell) *TemplatePlanner {
	return &TemplatePlanner{
		Template:    template,
		ResolvedMap: resolvedMap,
	}
}

// PlanInitial はテンプレートから初期マップを生成する
func (p *TemplatePlanner) PlanInitial(metaPlan *MetaPlan) error {
	// マップサイズを設定
	width := p.Template.Size.W
	height := p.Template.Size.H
	metaPlan.Level.TileWidth = consts.Tile(width)
	metaPlan.Level.TileHeight = consts.Tile(height)

	// タイル配列を初期化
	totalTiles := width * height
	metaPlan.Tiles = make([]rawschema.Tile, totalTiles)

	// セル配列を走査して地形を配置する
	for y, row := range p.ResolvedMap {
		for x := range row {
			cell := &row[x]
			idx := y*width + x
			if cell.Terrain == "" {
				return fmt.Errorf("%w: position %d, %d", errUndefinedCellTerrain, x, y)
			}
			name := rawschema.TileId(cell.Terrain)
			if name == maptemplate.GroundTerrain {
				if metaPlan.Ground == "" {
					return fmt.Errorf("position %d, %d: %w", x, y, ErrGroundNotSet)
				}
				name = metaPlan.Ground
			}
			metaPlan.Tiles[idx] = metaPlan.GetTile(name)
		}
	}

	return nil
}

// PlanMeta はテンプレートからメタ情報を配置する
func (p *TemplatePlanner) PlanMeta(metaPlan *MetaPlan) error {
	nextPortal := metaPlan.nextPortalIDs()
	// セル配列を走査してProps・NPCを配置する
	for y, row := range p.ResolvedMap {
		for x := range row {
			cell := row[x]
			if cell.Prop != "" {
				pos := plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
				prop := rawschema.PropId(cell.Prop)
				if nextPortal[prop] {
					metaPlan.NextPortals = append(metaPlan.NextPortals, PortalSpec{Coord: pos, ID: prop})
				} else {
					metaPlan.Props = append(metaPlan.Props, PropsSpec{Coord: pos, ID: prop})
				}
			}

			if cell.Decor != "" {
				metaPlan.Decors = append(metaPlan.Decors, DecorSpec{
					Coord: plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)},
					ID:    rawschema.DecorId(cell.Decor),
				})
			}

			if cell.NPC != "" {
				metaPlan.NPCs = append(metaPlan.NPCs, NPCSpec{
					Coord: plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)},
					ID:    rawschema.MemberId(cell.NPC),
				})
			}
		}
	}

	// スポーン地点をコピー
	metaPlan.SpawnPoints = append(metaPlan.SpawnPoints, p.Template.SpawnPoints...)

	return nil
}

// NewTemplatePlannerChain はテンプレートベースのPlannerChainを作成する
func NewTemplatePlannerChain(template *maptemplate.ChunkTemplate, resolvedMap [][]maptemplate.MapCell, seed uint64) (*PlannerChain, error) {
	width := consts.Tile(template.Size.W)
	height := consts.Tile(template.Size.H)

	chain := NewPlannerChain(width, height, seed)
	chain.PlanData.FixedPortals = true
	planner := NewTemplatePlanner(template, resolvedMap)
	chain.StartWith(planner)
	chain.With(planner) // PlanMeta用

	return chain, nil
}
