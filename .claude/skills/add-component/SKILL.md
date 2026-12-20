---
name: add-component
description: ECS のコンポーネントとクエリの設計の指針と、ruins にコンポーネントを追加する手順。型定義・登録表・生成・serde除外・テスト・段への並べ漏れを防ぐ。コンポーネント・マーカー・System を増やすとき、クエリを組むとき、判定が複雑になってコンポーネントの形を見直すときに使う
---

# コンポーネントの設計と追加

ruins のコンポーネントは登録表からコード生成される。手順を漏らすと保存破損や生成漏れになる。

## 設計の指針

決まりではなく指針として使う。指針どうしがぶつかることもあるので、今の形と組み直した形を並べて比べる。マーカーは、フィールドを持たず有無だけで意味を表すコンポーネントを指す。

### コンポーネントの形

- 作る前に、読み書きの頻度・持ち主・数を考える。
- 1つのコンポーネントには1つの目的を持たせる。判定に特例や分岐が増えたら、分けることを考える。分けた先で同じ状態が重なることもあるので比べる。
- 有無に2つの意味を持たせない。無いことが2通りに読めると、読む側すべてがその意味を知っていなければならない。
- 否定形のマーカーや種類の階層を作らず、性質はフィールドの値で持つ。値は付け忘れに気づきにくいので、持つべき実体が持つことをテストで確かめる。
- 今の状態から導ける値は持たず、読む側で導く。
- 要素を1つずつ扱うなら、コレクションでなく別の entity にする。
- 関数値を持たせない。実装を差し替えるならマーカーと、それを読む system で分ける。
- system どうしはコンポーネントを通してやり取りする。

### クエリとアクセス

- 一緒に読むデータだけを1つのコンポーネントにまとめ、何でも入りのコンポーネントを作らない。
- 対象はコンポーネントの組み合わせで絞る。組み合わせるのは安く、分け直すのは高い。
- 頻繁に変わる状態は、マーカーの有無でなくフィールドの値で持つ。マーカーの付け外しは archetype の移動になり重い。
- 名指しの読み書きより反復を使う。親と子のように両方を読むなら、数の多い側をクエリで回し、数の少ない側を名指しで引く。たとえば子をクエリして、それぞれの親を引く。
- 空間の検索のように反復に向かない用途は、ECS の外の構造に任せる。
- 付け外しはまとめて1度にする。
- Filter と Map は作り置いて使い回す。

## 手順

1. **型を定義する**
   - `internal/components/` に `type X struct{...}`（マーカーなら `struct{}`）。
   - doc コメントを付ける（体言止めは使わない）。

2. **登録表に1行追加する**
   - `internal/components/genspec/registry.go` の `Registry` に `{Field: "X"}, // …を保持する` を追加。説明は行末の `//` コメントに日本語で書く。文字列リテラルにすると gosmopolitan が源泉英語化違反として検知するため。
   - フィールド名＝型名にする。総称の型を型引数ごとに別のコンポーネントにするときは、`type ItemSource = Source[rawschema.ItemId]` のように具体化に別名を付け、その別名を登録する。

3. **生成する**
   - `make generate` を実行。`internal/components/components_gen.go`（EntitySpec / Components / InitializeComponents / AddEntity）が再生成される。
   - `components_gen.go` は生成物なので手編集しない。

4. **serde（保存）の要否を判断する**
   - 丸ごと保存なので既定で全コンポーネントが保存される。
   - 一時・実行時のみの状態は `internal/save/serde.go` の `skipComponents()` に追加する。対象例: ダーティフラグ、キャッシュ、イベント、`sync.Mutex` を含む型、interface スライス、struct-keyed map、毎フレーム算出値。
   - 保存する場合は serde 安全性を守る: interface を持たない、map のキーは string にする（struct キーの map は `json:"-"` + ロード時再構築）。

5. **テストを追加する**
   - `TestAddEntity_AllFields` が EntitySpec↔AddEntity の網羅を自動検証する。
   - 挙動テストを追加する。

6. **System を新規追加した場合は `systems.NewSchedule` の段に並べる**
   - 回す段は `w.Pass` の定数から選ぶ。並べた実体がそのまま回る。どの段にも並べない System は一度も回らない。
   - `TestNewSchedule_段ごとの並び` の期待値に足し、段の経路で働くことを確かめる挙動テストを書く。

## 検証

- `make generate` に差分が出ないこと（CI の generate-check が担保）。
- `make check` が緑。
- 保存するコンポーネントなら save の往復テストが通ること。

## 出典

- Sander Mertens, ECS_guidelines.md https://gist.github.com/SanderMertens/bfc957e911daf8aa9774933c15268441
- Ark, Performance tips https://mlange-42.github.io/ark/performance/
- Connascence https://en.wikipedia.org/wiki/Connascence 。有無の2つの意味は connascence of meaning にあたる。
- Hillel Wayne, Making Illegal States Unrepresentable https://buttondown.com/hillelwayne/archive/making-illegal-states-unrepresentable/ 。型で不正な状態を防ぐ形は、要件の変化に弱いことがある。
