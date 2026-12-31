package maptemplate

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"slices"
	"unicode/utf8"

	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/pelletier/go-toml/v2"
)

var (
	// errPaletteIDEmpty はパレットIDが空のときに返す
	errPaletteIDEmpty = errors.New("palette ID is empty")
	// errPaletteNoDefinition は文字の定義がどれもないときに返す
	errPaletteNoDefinition = errors.New("palette has no char definition")
	// errPaletteKeyNotSingleChar はパレットのキーが1文字でないときに返す
	errPaletteKeyNotSingleChar = errors.New("key must be a single character")
	// errPaletteTileRequired はPropsやNPCsのtileが未指定のときに返す
	errPaletteTileRequired = errors.New("tile is required")
	// errPaletteCharDuplicated は同じ文字が複数の分類で使われているときに返す
	errPaletteCharDuplicated = errors.New("char is duplicated")
	// errPalettePropIDAmbiguous は prop の id と乗り物と候補のうち、ちょうど1つでないときに返す
	errPalettePropIDAmbiguous = errors.New("prop needs exactly one of id, vehicle or candidates")
	// errPaletteCandidateAmbiguous は候補の id と乗り物のうち、ちょうど1つでないときに返す
	errPaletteCandidateAmbiguous = errors.New("candidate needs exactly one of id or vehicle")
	// errPaletteDecorIDRequired は地面の飾りの id が未指定のときに返す
	errPaletteDecorIDRequired = errors.New("decor id is required")
	// errPaletteItemGroupRequired は床の戦利品の itemGroup が未指定のときに返す
	errPaletteItemGroupRequired = errors.New("itemGroup is required")
	// errPaletteChanceOutOfRange は確率が 1 から 100 の外のときに返す
	errPaletteChanceOutOfRange = errors.New("chance must be in 1..100")
	// errPaletteRepeatInvalid は回数の範囲が [最小, 最大] で 0 <= 最小 <= 最大 でないときに返す
	errPaletteRepeatInvalid = errors.New("repeat must be [min, max] with 0 <= min <= max")
)

// PaletteEntry はパレットのProp/NPCマッピングの1エントリ
type PaletteEntry struct {
	ID   string `toml:"id"`
	Tile string `toml:"tile,omitempty"`
	// Vehicle は置物の代わりに、このマスを起点に部品の欠けた残骸として置く乗り物の行の id
	Vehicle string `toml:"vehicle,omitempty"`
	// Candidates は prop か乗り物を重み付きで選ぶ候補。ID と Vehicle と Candidates のうち1つだけを書く。候補の nullCandidate は何も置かない
	Candidates []WeightedID `toml:"candidates,omitempty"`
	// LootTable は収納の中身を引く itemTables の id。収納でなければ空
	LootTable string `toml:"lootTable,omitempty"`
}

// DecorEntry は草のような地面の飾りを置く文字の定義
type DecorEntry struct {
	// Tile は下に敷く地形
	Tile string `toml:"tile"`
	// ID は地面の飾りの表 decors の id
	ID string `toml:"id"`
}

// WeightedID は重み付きの候補の1つ
type WeightedID struct {
	ID string `toml:"id,omitempty"`
	// Vehicle は置物の代わりに残骸として置く乗り物の行の id。置物の候補でだけ書け、ID と一方だけを書く
	Vehicle string `toml:"vehicle,omitempty"`
	Weight  int    `toml:"weight"`
}

// ItemEntry は床に落ちる戦利品を置く文字の定義。家具など別の分類と同じ文字にも重ねて書け、そのマスの上に置く
type ItemEntry struct {
	// Tile は下に敷く地形。別の分類と重ねるときはそちらの地形を使うので省ける
	Tile string `toml:"tile,omitempty"`
	// ItemGroup は戦利品を引く itemGroups の id
	ItemGroup string `toml:"itemGroup"`
	// Chance は1回ごとにグループから引く確率。1 から 100 の百分率で、省くと必ず引く
	Chance *int `toml:"chance,omitempty"`
	// Repeat は引く回数の範囲 [最小, 最大]。省くと1回
	Repeat []int `toml:"repeat,omitempty"`
}

// BeingEntry は施設の敵の表から1体置く文字の定義
type BeingEntry struct {
	// Tile は下に敷く地形
	Tile string `toml:"tile"`
	// Chance は置く確率。1 から 100 の百分率で、省くと必ず置く
	Chance *int `toml:"chance,omitempty"`
}

// nullCandidate は部品と置き物の候補で、何も置かないことを表す名前
const nullCandidate = "null"

// NestedEntry は文字の位置を左上に部品を1つ置く定義。候補の nullCandidate は何も置かない
type NestedEntry struct {
	// Tile は文字のマスに敷く地形。部品が置かれると上書きされ、何も置かない候補のときだけ残る
	Tile string `toml:"tile"`
	// Chunks は置く部品の候補
	Chunks []WeightedChunkRef `toml:"chunks"`
}

// WeightedChunkRef は部品の候補の1つ
type WeightedChunkRef struct {
	Name   string `toml:"name"`
	Weight int    `toml:"weight"`
}

// Palette はマップ生成用のパレット定義
// terrainとPropsとNPCの文字マッピングを提供する
type Palette struct {
	ID          string                  `toml:"id"`
	Description string                  `toml:"description"`
	Terrain     map[string]string       `toml:"terrain,omitempty"` // {文字: terrain名}
	Props       map[string]PaletteEntry `toml:"props,omitempty"`   // {文字: Prop定義}
	Decors      map[string]DecorEntry   `toml:"decors,omitempty"`  // {文字: 地面の飾り}
	NPCs        map[string]PaletteEntry `toml:"npcs,omitempty"`    // {文字: NPC定義}
	Items       map[string]ItemEntry    `toml:"items,omitempty"`   // {文字: 床の戦利品}
	Beings      map[string]BeingEntry   `toml:"beings,omitempty"`  // {文字: 施設の敵の表から引く敵}
	Nested      map[string]NestedEntry  `toml:"nested,omitempty"`  // {文字: その位置を左上に置く部品}
}

// PaletteFile はTOMLファイルのルート構造
type PaletteFile struct {
	Palette Palette `toml:"palette"`
}

// PaletteLoader はパレット定義の読み込みを担当する
type PaletteLoader struct{}

// NewPaletteLoader はPaletteLoaderを生成する
func NewPaletteLoader() *PaletteLoader {
	return &PaletteLoader{}
}

// Load はio.Readerからパレット定義を読み込む
func (l *PaletteLoader) Load(r io.Reader) (*Palette, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("failed to read palette: %w", err)
	}

	var file PaletteFile
	if err := toml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse palette TOML: %w", err)
	}

	if err := l.validate(&file.Palette); err != nil {
		return nil, fmt.Errorf("failed to validate palette: %w", err)
	}

	return &file.Palette, nil
}

// LoadFile はTOMLファイルからパレット定義を読み込む
func (l *PaletteLoader) LoadFile(path string) (*Palette, error) {
	f, err := assets.FS.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read palette file: %w", err)
	}
	defer func() { _ = f.Close() }()

	return l.Load(f)
}

// validate はパレット定義の妥当性を検証する
func (l *PaletteLoader) validate(p *Palette) error {
	if p.ID == "" {
		return errPaletteIDEmpty
	}

	if len(p.Terrain)+len(p.Props)+len(p.Decors)+len(p.NPCs)+len(p.Items)+len(p.Beings)+len(p.Nested) == 0 {
		return errPaletteNoDefinition
	}

	for char := range p.Terrain {
		if utf8.RuneCountInString(char) != 1 {
			return fmt.Errorf("terrain %w: %q", errPaletteKeyNotSingleChar, char)
		}
	}
	for char, entry := range p.Props {
		if err := validateTileChar("props", char, entry.Tile); err != nil {
			return err
		}
		if count(entry.ID != "", entry.Vehicle != "", len(entry.Candidates) > 0) != 1 {
			return fmt.Errorf("props %w: %q", errPalettePropIDAmbiguous, char)
		}
		for _, c := range entry.Candidates {
			if (c.ID == "") == (c.Vehicle == "") {
				return fmt.Errorf("props %q: %w", char, errPaletteCandidateAmbiguous)
			}
			if c.Weight <= 0 {
				return fmt.Errorf("props %q candidate %q: %w: %d", char, c.ID, errNonPositiveWeight, c.Weight)
			}
		}
	}
	for char, entry := range p.Decors {
		if err := validateTileChar("decors", char, entry.Tile); err != nil {
			return err
		}
		if entry.ID == "" {
			return fmt.Errorf("decors %w: %q", errPaletteDecorIDRequired, char)
		}
	}
	for char, entry := range p.NPCs {
		if err := validateTileChar("npcs", char, entry.Tile); err != nil {
			return err
		}
	}
	for char, entry := range p.Beings {
		if err := validateTileChar("beings", char, entry.Tile); err != nil {
			return err
		}
		if !validChance(entry.Chance) {
			return fmt.Errorf("beings %q: %w: %d", char, errPaletteChanceOutOfRange, *entry.Chance)
		}
	}

	if err := validateItems(p.Items); err != nil {
		return err
	}
	if err := validateNested(p.Nested); err != nil {
		return err
	}

	// 床の戦利品は家具の上にも置くので、items の文字は他の分類と重ねてよい。重複の検査から外す
	used := make(map[string]string)
	for _, c := range []struct {
		category string
		chars    []string
	}{
		{"terrain", keysOf(p.Terrain)},
		{"props", keysOf(p.Props)},
		{"decors", keysOf(p.Decors)},
		{"npcs", keysOf(p.NPCs)},
		{"beings", keysOf(p.Beings)},
		{"nested", keysOf(p.Nested)},
	} {
		for _, char := range c.chars {
			if other, ok := used[char]; ok {
				return fmt.Errorf("%w: %q between %s and %s", errPaletteCharDuplicated, char, other, c.category)
			}
			used[char] = c.category
		}
	}

	return nil
}

// validateItems は床の戦利品の文字の定義を検証する
func validateItems(items map[string]ItemEntry) error {
	for char, entry := range items {
		if utf8.RuneCountInString(char) != 1 {
			return fmt.Errorf("items %w: %q", errPaletteKeyNotSingleChar, char)
		}
		if entry.ItemGroup == "" {
			return fmt.Errorf("items %w: %q", errPaletteItemGroupRequired, char)
		}
		if !validChance(entry.Chance) {
			return fmt.Errorf("items %q: %w: %d", char, errPaletteChanceOutOfRange, *entry.Chance)
		}
		if entry.Repeat != nil && (len(entry.Repeat) != 2 || entry.Repeat[0] < 0 || entry.Repeat[0] > entry.Repeat[1]) {
			return fmt.Errorf("items %q: %w: %v", char, errPaletteRepeatInvalid, entry.Repeat)
		}
	}
	return nil
}

// validateNested は部品の文字の定義を検証する
func validateNested(nested map[string]NestedEntry) error {
	for char, entry := range nested {
		if err := validateTileChar("nested", char, entry.Tile); err != nil {
			return err
		}
		if len(entry.Chunks) == 0 {
			return fmt.Errorf("nested %w: %q", errNoChunkCandidate, char)
		}
		for _, c := range entry.Chunks {
			if c.Weight <= 0 {
				return fmt.Errorf("nested %q chunk %q: %w: %d", char, c.Name, errNonPositiveWeight, c.Weight)
			}
		}
	}
	return nil
}

// validateTileChar は文字が1文字で、下に敷く地形を持つことを検証する
func validateTileChar(category, char, tile string) error {
	if utf8.RuneCountInString(char) != 1 {
		return fmt.Errorf("%s %w: %q", category, errPaletteKeyNotSingleChar, char)
	}
	if tile == "" {
		return fmt.Errorf("%s %w: %q", category, errPaletteTileRequired, char)
	}
	return nil
}

// GetTerrain は文字からterrain名を取得する。
// Terrain定義を優先し、なければProps/Decors/NPCsのTileフィールドを参照する
func (p *Palette) GetTerrain(char string) (string, bool) {
	if terrain, ok := p.Terrain[char]; ok {
		return terrain, true
	}
	if entry, ok := p.Props[char]; ok && entry.Tile != "" {
		return entry.Tile, true
	}
	if entry, ok := p.Decors[char]; ok {
		return entry.Tile, true
	}
	if entry, ok := p.NPCs[char]; ok && entry.Tile != "" {
		return entry.Tile, true
	}
	if entry, ok := p.Items[char]; ok && entry.Tile != "" {
		return entry.Tile, true
	}
	if entry, ok := p.Beings[char]; ok {
		return entry.Tile, true
	}
	if entry, ok := p.Nested[char]; ok {
		return entry.Tile, true
	}
	return "", false
}

// keysOf は map のキーを返す
func keysOf[V any](m map[string]V) []string {
	return slices.Collect(maps.Keys(m))
}

// MergePalettes は同じ文字を持たない複数のパレットを1つに合わせる。資材の絵が重ねるパレットがこの前提を満たすことは、FacilityTemplates が読み込みで検査する
func MergePalettes(palettes ...*Palette) *Palette {
	merged := &Palette{
		ID:          "merged",
		Description: "merged palette",
		Terrain:     make(map[string]string),
		Props:       make(map[string]PaletteEntry),
		Decors:      make(map[string]DecorEntry),
		NPCs:        make(map[string]PaletteEntry),
		Items:       make(map[string]ItemEntry),
		Beings:      make(map[string]BeingEntry),
		Nested:      make(map[string]NestedEntry),
	}

	for _, p := range palettes {
		maps.Copy(merged.Terrain, p.Terrain)
		maps.Copy(merged.Props, p.Props)
		maps.Copy(merged.Decors, p.Decors)
		maps.Copy(merged.NPCs, p.NPCs)
		maps.Copy(merged.Items, p.Items)
		maps.Copy(merged.Beings, p.Beings)
		maps.Copy(merged.Nested, p.Nested)
	}

	return merged
}

// PropPick は置物の文字から引いた1つ。置物の Prop か、残骸として置く乗り物の Vehicle のどちらか一方を持つ
type PropPick struct {
	Prop      string
	Vehicle   string
	LootTable string
}

// PickProp は文字から置物か乗り物と、収納の中身の表を引く。候補を持つ文字は rng で1つ選び、何も置かない候補なら ok が偽
func (p *Palette) PickProp(char string, rng *rand.Rand) (PropPick, bool) {
	entry, ok := p.Props[char]
	if !ok {
		return PropPick{}, false
	}
	if len(entry.Candidates) == 0 {
		return PropPick{Prop: entry.ID, Vehicle: entry.Vehicle, LootTable: entry.LootTable}, true
	}
	i, _ := random.Pick(rng, entry.Candidates, func(c WeightedID) float64 { return float64(c.Weight) })
	c := entry.Candidates[i]
	if c.ID == nullCandidate {
		return PropPick{}, false
	}
	return PropPick{Prop: c.ID, Vehicle: c.Vehicle, LootTable: entry.LootTable}, true
}

// count は真の数を返す
func count(conds ...bool) int {
	n := 0
	for _, c := range conds {
		if c {
			n++
		}
	}
	return n
}

// GetNPC は文字からNPC種別を取得する
func (p *Palette) GetNPC(char string) (string, bool) {
	entry, ok := p.NPCs[char]
	if !ok {
		return "", false
	}
	return entry.ID, true
}

// chars はパレットが定める文字を全て返す。分類をまたいで同じ文字は1度だけ返す
func (p *Palette) chars() []string {
	set := map[string]bool{}
	for _, keys := range [][]string{keysOf(p.Terrain), keysOf(p.Props), keysOf(p.Decors), keysOf(p.NPCs), keysOf(p.Items), keysOf(p.Beings), keysOf(p.Nested)} {
		for _, k := range keys {
			set[k] = true
		}
	}
	return slices.Collect(maps.Keys(set))
}

// roll はグループから引く回数を決める。回数の範囲から回数を選び、1回ごとに確率で引くかを決める
func (e ItemEntry) roll(rng *rand.Rand) int {
	n := 1
	if len(e.Repeat) == 2 {
		n = e.Repeat[0] + rng.IntN(e.Repeat[1]-e.Repeat[0]+1)
	}
	chance := chancePercent(e.Chance)
	if chance == 100 {
		return n
	}
	count := 0
	for range n {
		if rng.IntN(100) < chance {
			count++
		}
	}
	return count
}

// validChance は確率が省かれているか、1 から 100 に収まるかを返す
func validChance(c *int) bool {
	return c == nil || (*c >= 1 && *c <= 100)
}

// chancePercent は確率を百分率で返す。省くと必ずなので 100 にする
func chancePercent(c *int) int {
	if c == nil {
		return 100
	}
	return *c
}
