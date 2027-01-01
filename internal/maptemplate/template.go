package maptemplate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/pelletier/go-toml/v2"
)

// placeholderChar はプレースホルダ領域を示す文字
const placeholderChar = '@'

// placeholderStr はプレースホルダの文字列表現
const placeholderStr = "@"

// GroundTerrain はその場所の下地をそのまま残す地形。施設の庭や敷地の外に使い、置かれた区分の下地とつなげる。
// 地上では施設より先に置く地物のタイルも残るので、施設より先の地物は土の地面以外を置かない。施設を置くときに下が土の地面かを確かめる。
// ダンジョンのテンプレートで使うときは、そのダンジョンの行に下地 ground が要る
const GroundTerrain = "ground"

var (
	// errInvalidChunkName はチャンク名が "{幅}x{高さ}_名前" 形式でないときに返す
	errInvalidChunkName = errors.New("chunk name must be in '{width}x{height}_name' format")
	// errInvalidWidth はチャンク名の幅が整数でないときに返す
	errInvalidWidth = errors.New("failed to parse width")
	// errInvalidHeight はチャンク名の高さが整数でないときに返す
	errInvalidHeight = errors.New("failed to parse height")
	// errNonPositiveWeight は重みが正の整数でないときに返す
	errNonPositiveWeight = errors.New("weight must be a positive integer")
	// errNonPositiveSize はサイズが正の整数でないときに返す
	errNonPositiveSize = errors.New("size must be a positive integer")
	// errMapEmpty はマップが空のときに返す
	errMapEmpty = errors.New("map is empty")
	// errMapRowEmpty はマップの行が空のときに返す
	errMapRowEmpty = errors.New("map row is empty")
	// errMapRowLengthMismatch はマップの行ごとの長さが揃っていないときに返す
	errMapRowLengthMismatch = errors.New("map row length mismatch")
	// errInvalidEdge は部屋の絵の辺の種類が wall・door・open のどれでもないときに返す
	errInvalidEdge = errors.New("room edge must be wall, door or open")
	// errMapNotASCII はマップに ASCII でない文字があるときに返す
	errMapNotASCII = errors.New("map has a non-ASCII character")
	// errMapSizeMismatch はマップの実サイズが名前で定義したサイズと一致しないときに返す
	errMapSizeMismatch = errors.New("map size does not match defined size")
	// errCoordinateOutOfRange は座標がマップの範囲外のときに返す
	errCoordinateOutOfRange = errors.New("coordinate out of range")
	// errChunkNotFound は指定名のチャンクが登録されていないときに返す
	errChunkNotFound = errors.New("chunk not found")
	// errPaletteNotFound は指定名のパレットが登録されていないときに返す
	errPaletteNotFound = errors.New("palette not found")
	// errPaletteCharOverlap は1枚の絵が重ねる2つのパレットが同じ文字を持つときに返す
	errPaletteCharOverlap = errors.New("palettes share a char")
	// errNoChunkCandidate は選択できるチャンク候補がないときに返す
	errNoChunkCandidate = errors.New("chunk candidates are empty or total weight is 0")
	// errExpansionDepthExceeded はチャンク展開の深さが上限を超えたときに返す
	errExpansionDepthExceeded = errors.New("chunk expansion depth exceeded limit")
	// errCircularChunkReference はチャンクの循環参照を検出したときに返す
	errCircularChunkReference = errors.New("detected circular chunk reference")
	// errPlacementIDMissing はplacementのIDが未指定のときに返す
	errPlacementIDMissing = errors.New("ID is not specified")
	// errPlaceholderRemains は展開後のマップにプレースホルダが残っているときに返す
	errPlaceholderRemains = errors.New("unexpanded placeholder '@' remains in expanded map")
	// errIdentifierNotSingleChar は識別子が1文字でないときに返す
	errIdentifierNotSingleChar = errors.New("identifier must be a single character")
	// errIdentifierNotFound は識別子がマップ中に見つからないときに返す
	errIdentifierNotFound = errors.New("identifier not found")
	// errRegionIncomplete はプレースホルダの矩形領域がマップの範囲外にはみ出すときに返す
	errRegionIncomplete = errors.New("rectangular region is incomplete")
	// errInvalidPlaceholderChar はプレースホルダ領域に@と識別子以外の文字があるときに返す
	errInvalidPlaceholderChar = errors.New("invalid char")
	// errRegionSizeMismatch はプレースホルダ領域とチャンクのサイズが一致しないときに返す
	errRegionSizeMismatch = errors.New("placeholder region size does not match chunk size")
)

// MapCell はマップの1セルを表す解決済みオブジェクト。
// 各チャンクがパレットを独立に解決した結果を保持する
type MapCell struct {
	Terrain   string // 地形名
	Prop      string // Prop ID（なければ空文字）
	Vehicle   string // 残骸として置く乗り物の行の id。無ければ空。置物とは同じマスに書かない
	Decor     string // 地面の飾りの id。無ければ空
	NPC       string // NPC ID（なければ空文字）
	LootTable string // 収納の中身を引く itemTables の id。収納でなければ空
	ItemGroup string // 床に落ちる戦利品の itemGroup の id。無ければ空
	ItemCount int    // ItemGroup から引く回数。パレットの確率と回数の範囲から解決済み
	Being     bool   // 施設の敵の表から1体置く
}

// ResolveMapCells はマップ文字列をパレットで解決し、セル配列に変換する。
// パレットで解決できない文字は文字自体をTerrain名として使用する。prop の候補は rng で選ぶ
func ResolveMapCells(mapStr string, palette *Palette, rng *rand.Rand) [][]MapCell {
	lines := strings.Split(strings.TrimSpace(mapStr), "\n")
	cells := make([][]MapCell, len(lines))
	for y, line := range lines {
		runes := []rune(line)
		cells[y] = make([]MapCell, len(runes))
		for x, ch := range runes {
			charStr := string(ch)
			var cell MapCell
			if palette != nil {
				if terrain, ok := palette.GetTerrain(charStr); ok {
					cell.Terrain = terrain
				}
				if pick, ok := palette.PickProp(charStr, rng); ok {
					cell.Prop = pick.Prop
					cell.Vehicle = pick.Vehicle
					cell.LootTable = pick.LootTable
				}
				if decor, ok := palette.Decors[charStr]; ok {
					cell.Decor = decor.ID
				}
				if npc, ok := palette.GetNPC(charStr); ok {
					cell.NPC = npc
				}
				if item, ok := palette.Items[charStr]; ok {
					cell.ItemGroup = item.ItemGroup
					cell.ItemCount = item.roll(rng)
				}
				if being, ok := palette.Beings[charStr]; ok {
					chance := chancePercent(being.Chance)
					cell.Being = chance == 100 || rng.IntN(100) < chance
				}
			}
			// パレットで解決できなかった場合、文字自体をTerrain名として使用する
			if cell.Terrain == "" {
				cell.Terrain = charStr
			}
			cells[y][x] = cell
		}
	}
	return cells
}

// FormatResolvedMap はセル配列を可読文字列に変換する。
// 各セルは "terrain" 形式で、prop/NPCがあれば "terrain:prop" や "terrain:prop:npc" になる
func FormatResolvedMap(cells [][]MapCell) string {
	var sb strings.Builder
	for y, row := range cells {
		if y > 0 {
			sb.WriteByte('\n')
		}
		for x := range row {
			cell := &row[x]
			if x > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(cell.Terrain)
			if cell.Prop != "" || cell.NPC != "" {
				sb.WriteByte(':')
				sb.WriteString(cell.Prop)
			}
			if cell.NPC != "" {
				sb.WriteByte(':')
				sb.WriteString(cell.NPC)
			}
		}
	}
	return sb.String()
}

// ChunkTemplate はチャンクテンプレート定義
// すべてのマップ要素（小さな部品から大きなレイアウトまで）を表す
type ChunkTemplate struct {
	Name        string               `toml:"name"`     // キー
	Facility    rawschema.FacilityId `toml:"facility"` // この絵を使う施設の id。施設の絵でなければ空
	Edges       *ChunkEdges          `toml:"edges"`    // 部屋の絵の4つの辺の種類。複数のチャンクにまたがる建物の部屋でなければ省く
	Weight      int                  `toml:"weight"`   // 出現確率の重み
	Size        Size                 // マップサイズ（名前から自動パース）
	Palettes    []string             `toml:"palettes"`      // 使用するパレットID
	Map         string               `toml:"map,multiline"` // ASCIIマップ
	Placements  []ChunkPlacement     `toml:"placements"`    // ネストされたチャンクの配置
	SpawnPoints []SpawnPoint         `toml:"spawn_points"`  // スポーン地点の配置
}

// EdgeKind は部屋の絵の辺の種類
type EdgeKind string

const (
	// EdgeWall は辺の全体が壁
	EdgeWall EdgeKind = "wall"
	// EdgeDoor は辺の真ん中の2マスが扉で、残りが壁
	EdgeDoor EdgeKind = "door"
	// EdgeOpen は辺の全体が吹き抜け
	EdgeOpen EdgeKind = "open"
)

// ChunkEdges は部屋の絵の北・東・南・西の辺の種類
type ChunkEdges struct {
	North EdgeKind `toml:"north"`
	East  EdgeKind `toml:"east"`
	South EdgeKind `toml:"south"`
	West  EdgeKind `toml:"west"`
}

// array は辺を北・東・南・西の順に並べる
func (e ChunkEdges) array() [4]EdgeKind {
	return [4]EdgeKind{e.North, e.East, e.South, e.West}
}

// transformEdges は TransformCells と同じく、左右に反転してから左回りに quarterTurns 回だけ回したときの辺を返す。
// 左回りに回すと、北の辺は西へ、東は北へ、南は東へ、西は南へ移る
func transformEdges(edges [4]EdgeKind, quarterTurns int, mirror bool) [4]EdgeKind {
	n, e, s, w := edges[0], edges[1], edges[2], edges[3]
	if mirror {
		e, w = w, e
	}
	for range ((quarterTurns % 4) + 4) % 4 {
		n, e, s, w = e, s, w, n
	}
	return [4]EdgeKind{n, e, s, w}
}

// Size はマップのサイズ（幅×高さ）を表す
type Size struct {
	W int // 幅
	H int // 高さ
}

// String はサイズを "{幅}x{高さ}" 形式の文字列として返す
func (s Size) String() string {
	return fmt.Sprintf("%dx%d", s.W, s.H)
}

// ChunkPlacement はネストされたチャンクの配置情報
type ChunkPlacement struct {
	// チャンク名の配列（重み付き選択）
	// バリエーションの出し方には2つある
	// - マイナーな違い（内装配置の違いなど）: 同じ名前で作成する
	//   例: chunks = ["11x6_convenience_store"] → 2つの11x6_convenience_store, 11x6_convenience_store から選択する
	// - メジャーな違い（異なる用途の建物など）: 異なる名前を配列で列挙する
	//   例: chunks = ["11x6_convenience_store", "11x6_clinic"] → コンビニか整骨院のどちらかが選ばれる
	Chunks []string `toml:"chunks"`
	ID     string   `toml:"id"` // プレースホルダ識別子（右下に配置される1文字）
}

// SpawnPoint はスポーン地点の配置情報
// TOMLから読み込んだ後、mapplannerで使用される
type SpawnPoint struct {
	X int `toml:"x" json:"x"` // X座標
	Y int `toml:"y" json:"y"` // Y座標
}

// ChunkTemplateFile はTOMLファイルのルート構造
type ChunkTemplateFile struct {
	Chunks []ChunkTemplate `toml:"chunk"`
}

// TemplateLoader はテンプレート定義の読み込みを担当する
type TemplateLoader struct {
	chunkCache   map[string][]*ChunkTemplate // 同じ名前で複数のバリエーションをサポート
	paletteCache map[string]*Palette
}

// NewTemplateLoader はTemplateLoaderを生成する
func NewTemplateLoader() *TemplateLoader {
	return &TemplateLoader{
		chunkCache:   make(map[string][]*ChunkTemplate),
		paletteCache: make(map[string]*Palette),
	}
}

// FacilityTemplates は施設の絵、部品、パレットを読み込んだ loader を返す。資材は埋め込みで実行中に変わらないので、読み込みは1度だけ行う。
// 返す loader は全ての呼び手で共有するので、RegisterChunk や RegisterPalette で書き足さず、返った絵の中身も書き換えない
func FacilityTemplates() (*TemplateLoader, error) {
	return loadFacilityTemplates()
}

var loadFacilityTemplates = sync.OnceValues(func() (*TemplateLoader, error) {
	l := NewTemplateLoader()
	if err := l.registerAllChunks([]string{"levels/chunks", "levels/facilities", "levels/layouts"}); err != nil {
		return nil, err
	}
	if err := l.registerAllPalettes([]string{"levels/palettes"}); err != nil {
		return nil, err
	}
	if err := l.validatePalettesDisjoint(); err != nil {
		return nil, err
	}
	return l, nil
})

// Load はio.Readerからチャンクテンプレート定義を読み込む
func (l *TemplateLoader) Load(r io.Reader) ([]ChunkTemplate, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("failed to read template: %w", err)
	}

	var file ChunkTemplateFile
	if err := toml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse template TOML: %w", err)
	}

	for i := range file.Chunks {
		// 名前からサイズを自動設定
		if err := l.parseSizeFromName(&file.Chunks[i]); err != nil {
			return nil, fmt.Errorf("failed to parse template %d name: %w", i, err)
		}

		if err := l.validate(&file.Chunks[i]); err != nil {
			return nil, fmt.Errorf("failed to validate template %d: %w", i, err)
		}
	}

	return file.Chunks, nil
}

// LoadFile はTOMLファイルからチャンクテンプレート定義を読み込む
func (l *TemplateLoader) LoadFile(path string) ([]ChunkTemplate, error) {
	f, err := assets.FS.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read template file: %w", err)
	}
	defer func() { _ = f.Close() }()

	return l.Load(f)
}

// GetChunks はキャッシュから指定名のすべてのチャンクバリエーションを取得する
func (l *TemplateLoader) GetChunks(chunkName string) ([]*ChunkTemplate, error) {
	chunks, ok := l.chunkCache[chunkName]
	if !ok || len(chunks) == 0 {
		return nil, fmt.Errorf("%w: '%s'", errChunkNotFound, chunkName)
	}
	return chunks, nil
}

// Facilities は絵が登録されている施設の id を昇順で返す
func (l *TemplateLoader) Facilities() []rawschema.FacilityId {
	set := map[rawschema.FacilityId]bool{}
	for _, chunks := range l.chunkCache {
		for _, c := range chunks {
			if c.Facility != "" {
				set[c.Facility] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// FacilityChunkNames は施設 facility の絵の名前を昇順で返す
func (l *TemplateLoader) FacilityChunkNames(facility rawschema.FacilityId) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(l.chunkCache)) {
		if slices.ContainsFunc(l.chunkCache[name], func(c *ChunkTemplate) bool { return c.Facility == facility }) {
			names = append(names, name)
		}
	}
	return names
}

// GetMapLines はマップを行の配列として取得する
func (t *ChunkTemplate) GetMapLines() []string {
	return strings.Split(strings.TrimSpace(t.Map), "\n")
}

// GetCharAt は指定座標の文字を取得する
func (t *ChunkTemplate) GetCharAt(x, y int) (string, error) {
	lines := t.GetMapLines()
	if y < 0 || y >= len(lines) {
		return "", fmt.Errorf("y %w: %d", errCoordinateOutOfRange, y)
	}
	if x < 0 || x >= len(lines[y]) {
		return "", fmt.Errorf("x %w: %d", errCoordinateOutOfRange, x)
	}
	return string(lines[y][x]), nil
}

// FacilityChunk は施設 facility の1棟の絵から重み付きで1枚選び、展開したセル配列を返す。部屋の絵は選ばない
func (l *TemplateLoader) FacilityChunk(facility rawschema.FacilityId, seed uint64) (*ChunkTemplate, [][]MapCell, error) {
	var candidates []*ChunkTemplate
	for _, name := range slices.Sorted(maps.Keys(l.chunkCache)) {
		for _, c := range l.chunkCache[name] {
			if c.Facility == facility && c.Edges == nil {
				candidates = append(candidates, c)
			}
		}
	}
	chunk, err := l.selectChunkByWeightFromList(candidates, rand.New(rand.NewPCG(seed, mixSeed(seed, 0))))
	if err != nil {
		return nil, nil, fmt.Errorf("facility '%s': %w", facility, err)
	}
	cells, err := chunk.ExpandWithPlacements(l, mixSeed(seed, 1))
	if err != nil {
		return nil, nil, err
	}
	return chunk, cells, nil
}

// HasRooms は施設 facility が部屋の絵を持つかを返す
func (l *TemplateLoader) HasRooms(facility rawschema.FacilityId) bool {
	for _, chunks := range l.chunkCache {
		if slices.ContainsFunc(chunks, func(c *ChunkTemplate) bool { return c.Facility == facility && c.Edges != nil }) {
			return true
		}
	}
	return false
}

// FacilityRoom は施設 facility の部屋の絵から、北・東・南・西の辺が edges になる絵と向きを重みで1つ選び、
// 展開して向きを合わせたセル配列を返す。1枚の絵は回転と反転で、合う向きの数だけ候補になる
func (l *TemplateLoader) FacilityRoom(facility rawschema.FacilityId, edges [4]EdgeKind, seed uint64) (*ChunkTemplate, [][]MapCell, error) {
	var choices []roomChoice
	for _, name := range slices.Sorted(maps.Keys(l.chunkCache)) {
		for _, c := range l.chunkCache[name] {
			if c.Facility != facility || c.Edges == nil {
				continue
			}
			for _, mirror := range []bool{false, true} {
				for turns := range 4 {
					if transformEdges(c.Edges.array(), turns, mirror) == edges {
						choices = append(choices, roomChoice{chunk: c, turns: turns, mirror: mirror})
					}
				}
			}
		}
	}
	i, ok := random.Pick(rand.New(rand.NewPCG(seed, mixSeed(seed, 0))), choices, func(c roomChoice) float64 { return float64(c.chunk.Weight) })
	if !ok {
		return nil, nil, fmt.Errorf("facility '%s' room %v: %w", facility, edges, errNoChunkCandidate)
	}
	c := choices[i]
	cells, err := c.chunk.ExpandWithPlacements(l, mixSeed(seed, 1))
	if err != nil {
		return nil, nil, err
	}
	return c.chunk, TransformCells(cells, c.turns, c.mirror), nil
}

// RegisterChunk はチャンクテンプレートをキャッシュに登録する
func (l *TemplateLoader) RegisterChunk(t *ChunkTemplate) {
	l.chunkCache[t.Name] = append(l.chunkCache[t.Name], t)
}

// RegisterPalette はパレットをキャッシュに登録する
func (l *TemplateLoader) RegisterPalette(p *Palette) {
	l.paletteCache[p.ID] = p
}

// LoadTemplateByName はテンプレート名で展開済みテンプレートとパレットと解決済みセル配列を取得する。
// 同じ名前のバリエーションが複数ある場合、重み付きランダム選択する。
// 各チャンクは自身のパレットで独立に解決する
func (l *TemplateLoader) LoadTemplateByName(name string, seed uint64) (*ChunkTemplate, *Palette, [][]MapCell, error) {
	chunks, err := l.GetChunks(name)
	if err != nil {
		return nil, nil, nil, err
	}

	// 重み付きランダム選択
	rng := rand.New(rand.NewPCG(seed, seed))
	template, err := l.selectChunkByWeightFromList(chunks, rng)
	if err != nil {
		return nil, nil, nil, err
	}

	templateCopy := *template

	palettes := make([]*Palette, 0, len(templateCopy.Palettes))
	for _, paletteName := range templateCopy.Palettes {
		palette, ok := l.paletteCache[paletteName]
		if !ok {
			return nil, nil, nil, fmt.Errorf("%w: '%s'; register it in advance with RegisterPalette", errPaletteNotFound, paletteName)
		}
		palettes = append(palettes, palette)
	}

	mergedPalette := MergePalettes(palettes...)

	// セル配列に展開する
	resolvedMap, err := templateCopy.ExpandWithPlacements(l, seed)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to expand chunk: %w", err)
	}

	return &templateCopy, mergedPalette, resolvedMap, nil
}

// roomChoice は部屋の絵と、辺を合わせる向き
type roomChoice struct {
	chunk  *ChunkTemplate
	turns  int
	mirror bool
}

// parseSizeFromName は名前から "{幅}x{高さ}_" 形式のサイズをパースする
// 例: "5x5_meeting_room" -> Size = [5, 5]
func (l *TemplateLoader) parseSizeFromName(t *ChunkTemplate) error {
	// 名前から "{幅}x{高さ}_" 形式を探す
	parts := strings.Split(t.Name, "_")
	if len(parts) == 0 {
		return errors.New("chunk name is empty")
	}

	// 最初の部分が "{幅}x{高さ}" 形式かチェック
	sizePart := parts[0]
	dimensions := strings.Split(sizePart, "x")
	if len(dimensions) != 2 {
		return fmt.Errorf("%w: %s", errInvalidChunkName, t.Name)
	}

	width, err := strconv.Atoi(dimensions[0])
	if err != nil {
		return fmt.Errorf("%w: %s", errInvalidWidth, dimensions[0])
	}

	height, err := strconv.Atoi(dimensions[1])
	if err != nil {
		return fmt.Errorf("%w: %s", errInvalidHeight, dimensions[1])
	}

	t.Size = Size{W: width, H: height}
	return nil
}

// TransformCells は絵を左右に反転してから、左回りに quarterTurns 回だけ90度回したセル配列を返す
func TransformCells(cells [][]MapCell, quarterTurns int, mirror bool) [][]MapCell {
	out := cells
	if mirror {
		out = make([][]MapCell, len(cells))
		for y, row := range cells {
			out[y] = slices.Clone(row)
			slices.Reverse(out[y])
		}
	}
	for range ((quarterTurns % 4) + 4) % 4 {
		h, w := len(out), len(out[0])
		turned := make([][]MapCell, w)
		for ny := range w {
			turned[ny] = make([]MapCell, h)
			for nx := range h {
				turned[ny][nx] = out[nx][w-1-ny]
			}
		}
		out = turned
	}
	return out
}

// validate はテンプレート定義の妥当性を検証する
func (l *TemplateLoader) validate(t *ChunkTemplate) error {
	if t.Name == "" {
		return errors.New("chunk name key is empty")
	}

	if t.Weight <= 0 {
		return fmt.Errorf("%w: %d", errNonPositiveWeight, t.Weight)
	}

	if t.Size.W <= 0 || t.Size.H <= 0 {
		return fmt.Errorf("%w: %s", errNonPositiveSize, t.Size)
	}

	return l.validateMap(t)
}

// validateMap はマップの妥当性を検証する
func (l *TemplateLoader) validateMap(t *ChunkTemplate) error {
	if t.Edges != nil {
		for _, e := range t.Edges.array() {
			if e != EdgeWall && e != EdgeDoor && e != EdgeOpen {
				return fmt.Errorf("%w: %q", errInvalidEdge, e)
			}
		}
	}
	if t.Map == "" {
		return errMapEmpty
	}

	lines := strings.Split(strings.TrimSpace(t.Map), "\n")
	if len(lines) == 0 {
		return errMapEmpty
	}

	expectedWidth := utf8.RuneCountInString(lines[0])
	if expectedWidth == 0 {
		return errMapRowEmpty
	}

	for i, line := range lines {
		// プレースホルダや部品の位置はバイトの添字で引くので、1文字を1バイトに限る
		if j := strings.IndexFunc(line, func(r rune) bool { return r > unicode.MaxASCII }); j >= 0 {
			return fmt.Errorf("%w: row %d byte %d", errMapNotASCII, i, j)
		}
		lineWidth := utf8.RuneCountInString(line)
		if lineWidth != expectedWidth {
			return fmt.Errorf("%w: row %d expected %d, got %d", errMapRowLengthMismatch, i, expectedWidth, lineWidth)
		}
	}

	actualWidth := expectedWidth
	actualHeight := len(lines)
	if actualWidth != t.Size.W || actualHeight != t.Size.H {
		return fmt.Errorf("%w: actual size [%d, %d], defined size %s", errMapSizeMismatch, actualWidth, actualHeight, t.Size)
	}

	return nil
}

// loadChunk はチャンク定義を読み込んでキャッシュする
// 同じ名前のチャンクが複数ある場合、すべて登録される（バリエーション）
func (l *TemplateLoader) loadChunk(path string) error {
	templates, err := l.LoadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read chunk: %w", err)
	}

	for i := range templates {
		name := templates[i].Name
		l.chunkCache[name] = append(l.chunkCache[name], &templates[i])
	}

	return nil
}

// registerAllChunks は指定されたディレクトリ配下のすべての.tomlファイルをチャンクとして登録する
func (l *TemplateLoader) registerAllChunks(directories []string) error {
	for _, dir := range directories {
		entries, err := fs.ReadDir(assets.FS, dir)
		if err != nil {
			return fmt.Errorf("failed to read directory %s: %w", dir, err)
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
				continue
			}

			path := dir + "/" + entry.Name()
			if err := l.loadChunk(path); err != nil {
				return err
			}
		}
	}

	return nil
}

// registerAllPalettes は指定されたディレクトリ配下のすべての.tomlファイルをパレットとして登録する
func (l *TemplateLoader) registerAllPalettes(directories []string) error {
	paletteLoader := NewPaletteLoader()

	for _, dir := range directories {
		entries, err := fs.ReadDir(assets.FS, dir)
		if err != nil {
			return fmt.Errorf("failed to read directory %s: %w", dir, err)
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
				continue
			}

			path := dir + "/" + entry.Name()
			palette, err := paletteLoader.LoadFile(path)
			if err != nil {
				return fmt.Errorf("failed to read palette %s: %w", path, err)
			}

			l.paletteCache[palette.ID] = palette
		}
	}

	return nil
}

// validatePalettesDisjoint は、絵ごとに重ねるパレットどうしが同じ文字を持たないことを検証する。
// 重ねる順で文字の意味が変わらないよう、1つの文字は1つのパレットだけが定める。
// 床の戦利品を家具に重ねる文字は、同じパレットの中で書く
func (l *TemplateLoader) validatePalettesDisjoint() error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(l.chunkCache)) {
		for _, c := range l.chunkCache[name] {
			owner := map[string]string{}
			for _, id := range c.Palettes {
				p, ok := l.paletteCache[id]
				if !ok {
					errs = append(errs, fmt.Errorf("chunk %s: %w: '%s'", name, errPaletteNotFound, id))
					continue
				}
				for _, char := range slices.Sorted(slices.Values(p.chars())) {
					other, ok := owner[char]
					if !ok {
						owner[char] = id
						continue
					}
					errs = append(errs, fmt.Errorf("chunk %s: %w: %q in %s and %s", name, errPaletteCharOverlap, char, other, id))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// selectChunkByWeight は重みづけランダム選択でチャンクを選択する
// 各チャンク名に複数のバリエーションがある場合、すべてを候補に含める
func (l *TemplateLoader) selectChunkByWeight(chunkNames []string, rng *rand.Rand) (*ChunkTemplate, error) {
	if len(chunkNames) == 0 {
		return nil, errNoChunkCandidate
	}

	candidates := make([]*ChunkTemplate, 0)

	// 各チャンク名のすべてのバリエーションを候補に追加
	for _, name := range chunkNames {
		chunks, err := l.GetChunks(name)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, chunks...)
	}

	return l.selectChunkByWeightFromList(candidates, rng)
}

// buildMergedPalette はパレット名のリストからマージ済みパレットを構築する
func (l *TemplateLoader) buildMergedPalette(paletteNames []string) *Palette {
	if len(paletteNames) == 0 {
		return nil
	}
	palettes := make([]*Palette, 0, len(paletteNames))
	for _, name := range paletteNames {
		if p, ok := l.paletteCache[name]; ok {
			palettes = append(palettes, p)
		}
	}
	if len(palettes) == 0 {
		return nil
	}
	return MergePalettes(palettes...)
}

// selectChunkByWeightFromList はChunkTemplateのリストから重み付きランダム選択する
func (l *TemplateLoader) selectChunkByWeightFromList(candidates []*ChunkTemplate, rng *rand.Rand) (*ChunkTemplate, error) {
	i, ok := random.Pick(rng, candidates, func(c *ChunkTemplate) float64 { return float64(c.Weight) })
	if !ok {
		return nil, errNoChunkCandidate
	}
	return candidates[i], nil
}

// ExpandWithPlacements はplacements方式でチャンクを展開し、解決済みセル配列を返す。
// 各子チャンクは自身のパレットで独立に解決してからオーバーレイする。
func (t *ChunkTemplate) ExpandWithPlacements(loader *TemplateLoader, seed uint64) ([][]MapCell, error) {
	visiting := make(map[string]bool)
	return t.expandWithPlacementsRecursive(loader, seed, 0, visiting)
}

// expandWithPlacementsRecursive はチャンクを再帰的に展開し、セル配列を返す。
// 各チャンクは自身のパレットで独立に解決する
func (t *ChunkTemplate) expandWithPlacementsRecursive(loader *TemplateLoader, seed uint64, depth int, visiting map[string]bool) ([][]MapCell, error) {
	const maxDepth = 10

	if depth > maxDepth {
		return nil, fmt.Errorf("%w: %d", errExpansionDepthExceeded, maxDepth)
	}

	if visiting[t.Name] {
		return nil, fmt.Errorf("%w: %s", errCircularChunkReference, t.Name)
	}

	// このチャンクのパレットで文字をセルに解決する
	palette := loader.buildMergedPalette(t.Palettes)
	cells := ResolveMapCells(t.Map, palette, rand.New(rand.NewPCG(seed, mixSeed(seed, 0))))

	visiting[t.Name] = true
	defer delete(visiting, t.Name)

	if err := t.expandNested(loader, palette, cells, seed, depth, visiting); err != nil {
		return nil, err
	}
	if len(t.Placements) == 0 {
		return cells, nil
	}

	lines := t.GetMapLines()
	rng := rand.New(rand.NewPCG(seed, seed))

	// 最初に全ての識別子の位置を検出（元のマップから）
	placementRegions := make([][]placeholderRegion, len(t.Placements))

	for idx, placement := range t.Placements {
		if placement.ID == "" {
			return nil, fmt.Errorf("placement %d: %w", idx, errPlacementIDMissing)
		}

		regions, err := findAllPlaceholderRegionsByID(lines, placement.ID)
		if err != nil {
			return nil, fmt.Errorf("placement %d (ID='%s'): %w", idx, placement.ID, err)
		}

		placementRegions[idx] = regions
	}

	// 各placements定義を処理。同じIDが複数箇所にある場合はそれぞれ独立に展開する
	for idx, placement := range t.Placements {
		for regionIdx, region := range placementRegions[idx] {
			// チャンクを重み付き選択（領域ごとに独立して選択する）
			selectedChunk, err := loader.selectChunkByWeight(placement.Chunks, rng)
			if err != nil {
				return nil, fmt.Errorf("failed to select chunk (placement %d, region %d): %w", idx, regionIdx, err)
			}

			// 再帰的に展開（子は自身のパレットで解決する）
			regionSeed := mixSeed(seed, uint64(idx)*1000+uint64(regionIdx)+1)
			childCells, err := selectedChunk.expandWithPlacementsRecursive(loader, regionSeed, depth+1, visiting)
			if err != nil {
				return nil, err
			}

			// サイズチェック
			if len(childCells) != selectedChunk.Size.H {
				return nil, fmt.Errorf("chunk '%s' height mismatch: expected %d, got %d", selectedChunk.Name, selectedChunk.Size.H, len(childCells))
			}
			if len(childCells) > 0 && len(childCells[0]) != selectedChunk.Size.W {
				return nil, fmt.Errorf("chunk '%s' width mismatch: expected %d, got %d", selectedChunk.Name, selectedChunk.Size.W, len(childCells[0]))
			}

			// サイズの完全一致を検証
			if region.width != selectedChunk.Size.W || region.height != selectedChunk.Size.H {
				return nil, fmt.Errorf(
					"parent chunk '%s': placement %d (ID='%s', child chunk='%s'): %w: region [%d,%d] at position [%d,%d], chunk size %s",
					t.Name, idx, placement.ID, selectedChunk.Name, errRegionSizeMismatch, region.width, region.height, region.x, region.y, selectedChunk.Size,
				)
			}

			// 子のセルを親のセルにオーバーレイする
			for cy := range selectedChunk.Size.H {
				for cx := range selectedChunk.Size.W {
					targetX := region.x + cx
					targetY := region.y + cy
					if targetY < len(cells) && targetX < len(cells[targetY]) {
						cells[targetY][targetX] = childCells[cy][cx]
					}
				}
			}
		}
	}

	// 展開後にTerrainが空のセル（未解決プレースホルダ）がないか検証
	if err := validateNoPlaceholdersRemaining(cells); err != nil {
		return nil, err
	}

	return cells, nil
}

// expandNested はパレットの部品の文字の位置に、候補から選んだ部品を左上を合わせて重ねる
func (t *ChunkTemplate) expandNested(loader *TemplateLoader, palette *Palette, cells [][]MapCell, seed uint64, depth int, visiting map[string]bool) error {
	if palette == nil || len(palette.Nested) == 0 {
		return nil
	}
	rng := rand.New(rand.NewPCG(seed, mixSeed(seed, 1)))
	for y, line := range t.GetMapLines() {
		for x, ch := range []rune(line) {
			entry, ok := palette.Nested[string(ch)]
			if !ok {
				continue
			}
			i, ok := random.Pick(rng, entry.Chunks, func(c WeightedChunkRef) float64 { return float64(c.Weight) })
			if !ok {
				return fmt.Errorf("chunk '%s' nested %q: %w", t.Name, ch, errNoChunkCandidate)
			}
			if entry.Chunks[i].Name == nullCandidate {
				continue
			}
			child, err := loader.selectChunkByWeight([]string{entry.Chunks[i].Name}, rng)
			if err != nil {
				return fmt.Errorf("chunk '%s' nested %q: %w", t.Name, ch, err)
			}
			if y+child.Size.H > len(cells) || x+child.Size.W > len(cells[y]) {
				return fmt.Errorf("chunk '%s' nested %q at [%d,%d] child '%s' %s: %w", t.Name, ch, x, y, child.Name, child.Size, errRegionIncomplete)
			}
			childCells, err := child.expandWithPlacementsRecursive(loader, mixSeed(seed, uint64(y*len(line)+x)+2), depth+1, visiting)
			if err != nil {
				return err
			}
			for cy, row := range childCells {
				copy(cells[y+cy][x:], row)
			}
		}
	}
	return nil
}

// validateNoPlaceholdersRemaining は展開後のセル配列にプレースホルダが残っていないか検証する
func validateNoPlaceholdersRemaining(cells [][]MapCell) error {
	for y, row := range cells {
		for x := range row {
			if row[x].Terrain == placeholderStr {
				return fmt.Errorf("%w at x=%d, y=%d", errPlaceholderRemains, x, y)
			}
		}
	}
	return nil
}

// placeholderRegion はプレースホルダ領域の位置とサイズ
type placeholderRegion struct {
	x, y, width, height int
}

// findAllPlaceholderRegionsByID は識別子に一致する全てのプレースホルダ領域を検出する。
// 同じIDが複数箇所にある場合、それぞれ独立した領域として返す
func findAllPlaceholderRegionsByID(lines []string, id string) ([]placeholderRegion, error) {
	if len(id) != 1 {
		return nil, fmt.Errorf("%w: %q", errIdentifierNotSingleChar, id)
	}

	idChar := rune(id[0])

	positions := findAllIdentifierPositions(lines, idChar)
	if len(positions) == 0 {
		return nil, fmt.Errorf("%w: '%s'", errIdentifierNotFound, id)
	}

	var regions []placeholderRegion
	for _, pos := range positions {
		idX, idY := pos[0], pos[1]

		startX := findLeftEdge(lines, idY, idX, placeholderChar, idChar)
		tempWidth := calculateRowWidth(lines[idY], startX, placeholderChar, idChar)
		startY := findTopEdge(lines, idY, startX, tempWidth, placeholderChar, idChar)
		width := calculateRowWidth(lines[startY], startX, placeholderChar, idChar)
		height := calculateHeight(lines, startY, startX, placeholderChar, idChar)

		if err := validateRectangle(lines, id, startX, startY, width, height, placeholderChar, idChar); err != nil {
			return nil, err
		}

		regions = append(regions, placeholderRegion{x: startX, y: startY, width: width, height: height})
	}

	return regions, nil
}

// findAllIdentifierPositions は識別子の全出現位置を返す
func findAllIdentifierPositions(lines []string, idChar rune) [][2]int {
	var positions [][2]int
	for y, line := range lines {
		for x, ch := range line {
			if ch == idChar {
				positions = append(positions, [2]int{x, y})
			}
		}
	}
	return positions
}

// findLeftEdge は左端を探す
func findLeftEdge(lines []string, idY, idX int, placeholder, idChar rune) int {
	startX := idX
	for startX > 0 {
		ch := rune(lines[idY][startX-1])
		if ch == placeholder || ch == idChar {
			startX--
		} else {
			break
		}
	}
	return startX
}

// calculateRowWidth は行の幅を計算
func calculateRowWidth(line string, startX int, placeholder, idChar rune) int {
	width := 0
	for x := startX; x < len(line); x++ {
		ch := rune(line[x])
		if ch == placeholder || ch == idChar {
			width++
		} else {
			break
		}
	}
	return width
}

// findTopEdge は上端を探す
func findTopEdge(lines []string, idY, startX, tempWidth int, placeholder, idChar rune) int {
	startY := idY
	for startY > 0 {
		if startX+tempWidth > len(lines[startY-1]) {
			break
		}
		allMatch := true
		for x := startX; x < startX+tempWidth; x++ {
			ch := rune(lines[startY-1][x])
			if ch != placeholder && ch != idChar {
				allMatch = false
				break
			}
		}
		if allMatch {
			startY--
		} else {
			break
		}
	}
	return startY
}

// calculateHeight は高さを計算
func calculateHeight(lines []string, startY, startX int, placeholder, idChar rune) int {
	height := 0
	for y := startY; y < len(lines) && startX < len(lines[y]); y++ {
		ch := rune(lines[y][startX])
		if ch == placeholder || ch == idChar {
			height++
		} else {
			break
		}
	}
	return height
}

// validateRectangle は矩形領域全体が@または識別子で埋まっているか検証
func validateRectangle(lines []string, id string, startX, startY, width, height int, placeholder, idChar rune) error {
	for dy := range height {
		y := startY + dy
		if y >= len(lines) {
			return fmt.Errorf("identifier '%s': %w; y=%d out of range", id, errRegionIncomplete, y)
		}
		for dx := range width {
			x := startX + dx
			if x >= len(lines[y]) {
				return fmt.Errorf("identifier '%s': %w; x=%d, y=%d out of range", id, errRegionIncomplete, x, y)
			}
			ch := rune(lines[y][x])
			if ch != placeholder && ch != idChar {
				return fmt.Errorf(
					"identifier '%s': %w '%c' in placeholder region [%d,%d]; expected '@' or '%s'",
					id, errInvalidPlaceholderChar, ch, x, y, id,
				)
			}
		}
	}
	return nil
}

// validatePlaceholders はプレースホルダ(@)とplacementsの整合性を検証する
func (t *ChunkTemplate) validatePlaceholders(loader *TemplateLoader) error {
	lines := t.GetMapLines()

	// 各placements定義をチェック
	for idx, placement := range t.Placements {
		// チャンクの最初のバリエーションからサイズを取得（すべて同じサイズのはず）
		chunks, err := loader.GetChunks(placement.Chunks[0])
		if err != nil {
			return fmt.Errorf("placement %d: %w", idx, err)
		}
		if len(chunks) == 0 {
			return fmt.Errorf("placement %d: %w: '%s'", idx, errChunkNotFound, placement.Chunks[0])
		}

		expectedWidth := chunks[0].Size.W
		expectedHeight := chunks[0].Size.H

		// 識別子から位置を検出して検証
		if placement.ID == "" {
			return fmt.Errorf("placement %d (%s): %w", idx, placement.Chunks[0], errPlacementIDMissing)
		}

		regions, err := findAllPlaceholderRegionsByID(lines, placement.ID)
		if err != nil {
			return fmt.Errorf("placement %d (%s): %w", idx, placement.Chunks[0], err)
		}

		// 全領域のサイズの完全一致を検証
		for regionIdx, region := range regions {
			if region.width != expectedWidth || region.height != expectedHeight {
				return fmt.Errorf(
					"parent chunk '%s': placement %d (ID='%s', region %d, child chunk='%s'): %w: region [%d,%d] at position [%d,%d], chunk size %s",
					t.Name, idx, placement.ID, regionIdx, placement.Chunks[0], errRegionSizeMismatch, region.width, region.height, region.x, region.y, chunks[0].Size,
				)
			}
		}
	}

	return nil
}

// mixSeed は親の seed と番号から子の seed を作る。加算だと隣り合う番号の子が似た乱数列を引くので撹拌する
func mixSeed(seed, n uint64) uint64 {
	z := seed + n*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
