package query

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSortEntities(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		entities func(w w.World) []ecs.Entity
		expected []string
	}{
		{
			name: "アイテムのソート",
			entities: func(world w.World) []ecs.Entity {
				item1 := world.ECS.NewEntity()
				world.Components.Name.Add(item1, &gc.Name{Name: "Zebra Item"})

				item2 := world.ECS.NewEntity()
				world.Components.Name.Add(item2, &gc.Name{Name: "Alpha Item"})

				item3 := world.ECS.NewEntity()
				world.Components.Name.Add(item3, &gc.Name{Name: "Beta Item"})

				return []ecs.Entity{item1, item2, item3}
			},
			expected: []string{"Alpha Item", "Beta Item", "Zebra Item"},
		},
		{
			name: "空のリスト",
			entities: func(_ w.World) []ecs.Entity {
				return []ecs.Entity{}
			},
			expected: []string{},
		},
		{
			name: "日本語名のソート",
			entities: func(world w.World) []ecs.Entity {
				item1 := world.ECS.NewEntity()
				world.Components.Name.Add(item1, &gc.Name{Name: "剣"})

				item2 := world.ECS.NewEntity()
				world.Components.Name.Add(item2, &gc.Name{Name: "盾"})

				item3 := world.ECS.NewEntity()
				world.Components.Name.Add(item3, &gc.Name{Name: "鎧"})

				return []ecs.Entity{item1, item2, item3}
			},
			expected: []string{"剣", "盾", "鎧"}, // UTF-8コード順
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// 各テストケースで新しいworldを作成
			world := testutil.InitTestWorld(t)

			entities := tt.entities(world)
			sorted := SortEntities(world, entities)

			// ソート結果の検証
			assert.Len(t, sorted, len(tt.expected))
			for i, entity := range sorted {
				if len(tt.expected) > 0 {
					if world.Components.Name.Has(entity) {
						name := world.Components.Name.Get(entity)
						assert.Equal(t, tt.expected[i], string(name.Name))
					}
				}
			}
		})
	}
}

// TestSortEntities_同名は鮮度で決定的に並び削除後も入れ替わらない は、同名の別スタックが
// ECS の走査順でなく鮮度で決定的に並ぶこと、先頭スタックを消しても残りが入れ替わらないことを固定する。
// これがないとドロップの swap-remove で並びが崩れる。
func TestSortEntities_同名は鮮度で決定的に並び削除後も入れ替わらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	mk := func(rot consts.Turn) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Name.Add(e, &gc.Name{Name: "Biscuit"})
		world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "biscuit"})
		world.Components.Perishable.Add(e, &gc.Perishable{StageLength: 30000, RotAccrued: rot, Rate: 1})
		return e
	}
	// わざと腐敗→新鮮→劣化の順で作る。走査順に依存しないことを見る
	mk(70000)
	fresh := mk(0)
	mk(40000)

	stages := func() []rawschema.FreshnessStageId {
		var all []ecs.Entity
		q := ecs.NewFilter1[gc.Perishable](world.ECS).Query()
		for q.Next() {
			all = append(all, q.Entity())
		}
		sorted := SortEntities(world, all)
		out := make([]rawschema.FreshnessStageId, 0, len(sorted))
		for _, e := range sorted {
			s, _ := FreshnessStageOf(world, e)
			out = append(out, s)
		}
		return out
	}

	assert.Equal(t, []rawschema.FreshnessStageId{rawschema.Fresh, rawschema.Stale, rawschema.Rotten}, stages(),
		"作成順に依らず新鮮→劣化→腐敗の固定順")

	// 先頭(新鮮)を削除。Ark の swap-remove で格納順が変わる状況を作る
	world.ECS.RemoveEntity(fresh)
	assert.Equal(t, []rawschema.FreshnessStageId{rawschema.Stale, rawschema.Rotten}, stages(),
		"先頭を捨てても残りは入れ替わらない")
}

// TestSortEntities_同名同鮮度は装備指紋で決定的に並ぶ は、性能違いの同名武器が
// 作成順に依らず同じ並びになることを固定する。指紋の副キーが無いと走査順に落ち、
// ドロップ等の swap-remove で並びが入れ替わる
func TestSortEntities_同名同鮮度は装備指紋で決定的に並ぶ(t *testing.T) {
	t.Parallel()

	damages := func(world w.World, order []int) []int {
		entities := make([]ecs.Entity, 0, len(order))
		for _, damage := range order {
			e := world.ECS.NewEntity()
			world.Components.Name.Add(e, &gc.Name{Name: "Sword"})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "sword"})
			world.Components.Melee.Add(e, &gc.Melee{Accuracy: 80, Damage: damage})
			entities = append(entities, e)
		}
		sorted := SortEntities(world, entities)
		out := make([]int, 0, len(sorted))
		for _, e := range sorted {
			out = append(out, world.Components.Melee.Get(e).Damage)
		}
		return out
	}

	worldA := testutil.InitTestWorld(t)
	worldB := testutil.InitTestWorld(t)
	// 作成順を逆にしても同じ並びになる
	assert.Equal(t, damages(worldA, []int{5, 12, 9}), damages(worldB, []int{9, 12, 5}),
		"性能違いの同名武器は作成順に依らず決定的に並ぶ")
}

func TestSortEntities_同名は残量の多い順に並び削除後も入れ替わらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	mk := func(current int) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Name.Add(e, &gc.Name{Name: "Torch"})
		world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "torch"})
		world.Components.Charge.Add(e, &gc.Charge{Max: 600, Current: current})
		return e
	}
	mk(120)
	full := mk(600)
	mk(300)

	charges := func() []int {
		var all []ecs.Entity
		q := ecs.NewFilter1[gc.Charge](world.ECS).Query()
		for q.Next() {
			all = append(all, q.Entity())
		}
		sorted := SortEntities(world, all)
		out := make([]int, 0, len(sorted))
		for _, e := range sorted {
			out = append(out, world.Components.Charge.Get(e).Current)
		}
		return out
	}

	assert.Equal(t, []int{600, 300, 120}, charges(), "作成順に依らず残量の多い順")

	// 先頭を削除。Ark の swap-remove で格納順が変わる状況を作る
	world.ECS.RemoveEntity(full)
	assert.Equal(t, []int{300, 120}, charges(), "先頭を捨てても残りは入れ替わらない")
}

func TestSortEntitiesWithMixedComponents(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// Nameコンポーネントを持つエンティティと持たないエンティティの混在
	entity1 := world.ECS.NewEntity()
	world.Components.Name.Add(entity1, &gc.Name{Name: "Charlie"})

	entity2 := world.ECS.NewEntity()
	// Nameコンポーネントなし

	entity3 := world.ECS.NewEntity()
	world.Components.Name.Add(entity3, &gc.Name{Name: "Alice"})

	entity4 := world.ECS.NewEntity()
	// Nameコンポーネントなし

	entity5 := world.ECS.NewEntity()
	world.Components.Name.Add(entity5, &gc.Name{Name: "Bob"})

	entities := []ecs.Entity{entity1, entity2, entity3, entity4, entity5}

	// ソート実行
	sorted := SortEntities(world, entities)

	// Nameコンポーネントを持つエンティティのみがソートされる
	require.Len(t, sorted, 3, "Nameコンポーネントを持つエンティティのみが返されるべき")

	// ソート順の確認
	name1 := world.Components.Name.Get(sorted[0])
	name2 := world.Components.Name.Get(sorted[1])
	name3 := world.Components.Name.Get(sorted[2])

	assert.Equal(t, i18n.Msgid("Alice"), name1.Name)
	assert.Equal(t, i18n.Msgid("Bob"), name2.Name)
	assert.Equal(t, i18n.Msgid("Charlie"), name3.Name)
}

// TestSortEntities_同名で行のidが無ければ副キーは空文字扱いで安定ソートに落ちる は、
// GetEntityID が行から生まれていないエンティティに空文字を返し、
// 同名の並びが安定ソートで作成順のまま保たれることを固定する。
func TestSortEntities_同名で行のidが無ければ副キーは空文字扱いで安定ソートに落ちる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	first := world.ECS.NewEntity()
	world.Components.Name.Add(first, &gc.Name{Name: "拾い物"})

	second := world.ECS.NewEntity()
	world.Components.Name.Add(second, &gc.Name{Name: "拾い物"})

	sorted := SortEntities(world, []ecs.Entity{first, second})

	require.Len(t, sorted, 2)
	assert.Equal(t, first, sorted[0], "行のidが無ければ副キーは空文字で並び、安定ソートで作成順を保つ")
	assert.Equal(t, second, sorted[1])
}

func TestSortEntities_同名で行のidが違えば副キーで順序が決まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 作成順を行のid順と逆にして、走査順でなく副キーで並ぶことを確認する
	later := world.ECS.NewEntity()
	world.Components.Name.Add(later, &gc.Name{Name: "拾い物"})
	world.Components.ItemSource.Add(later, &gc.ItemSource{ID: "zzz"})

	earlier := world.ECS.NewEntity()
	world.Components.Name.Add(earlier, &gc.Name{Name: "拾い物"})
	world.Components.ItemSource.Add(earlier, &gc.ItemSource{ID: "aaa"})

	sorted := SortEntities(world, []ecs.Entity{later, earlier})

	require.Len(t, sorted, 2)
	assert.Equal(t, earlier, sorted[0], "行のidが小さい方が先")
	assert.Equal(t, later, sorted[1])
}

func TestSortEntitiesEmptyAndNilCases(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 空のリストのテスト
	emptyList := []ecs.Entity{}
	sortedEmpty := SortEntities(world, emptyList)
	assert.Empty(t, sortedEmpty, "空のリストは空のまま返されるべき")

	// nilリストのテスト（もし実装で対応する場合）
	var nilList []ecs.Entity
	sortedNil := SortEntities(world, nilList)
	assert.Empty(t, sortedNil, "nilリストは空のリストとして返されるべき")
}
