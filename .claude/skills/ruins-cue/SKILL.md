---
name: ruins-cue
description: raw のスキーマを CUE で書き換えるときの規約と手順。raw.toml に型・フィールド・列挙値・参照・制約を足すとき、internal/rawschema の CUE や生成器を触るときに使う
---

# ruins CUE スキーマ規約

raw のデータの形・値の制約・行の間の参照は `internal/rawschema/*.cue` を唯一の源泉にする。

## 配置

- `schema.cue`: 型と制約。定義 `#X` が Go の型になる。
- `refs.cue`: 参照を引く id の索引。隠しフィールドに置く。
- `root.cue`: 検証するデータの最上位を `#Raws` に結ぶ。
- `gen/`: CUE から `models_gen.go` を書き出す生成器。ルートの `gen.go` の `go generate` から呼ぶ。raw の型だけを作り直すときはルートで `go generate -run rawschema .` を走らせる。
- `rawcheck/`: CUE で raw を検証する。テストからだけ使い、ゲームのバイナリには CUE を入れない。

## 変更の手順

1. `schema.cue` を直す。
2. `make generate` で `models_gen.go` を再生成する。生成物は手編集しない。
3. `make fmt` で CUE を整形する。中身は `go tool cue fmt ./internal/rawschema/`。
4. `make check` で検証する。生成物の差分もコミットする。

## 型の書き方

- スカラーは名前付きの定義にし、型の土台を必ず明示する。`#EntryWeight: number & >=0` のように書く。`>=0` だけでは Go の型が決まらない。
- 整数は既定で `int` にし Go の `int` に写す。幅を固定したいときだけ `@rawgen(type=int32)` を付ける。ドメインを Go の `int` で計算するなら `int` のままにし、キャストを生まない。
- 値の集合を列挙にするか表にするかは、ゲームの振る舞いのコードが値を名指しするかで決める。
  - 名指しするなら列挙にする。値を raw から消すと定数が消え、Go がコンパイルで落ちる。囲い `#Shelter` は気温の計算が `rawschema.Outdoor` を名指しするので列挙。値ごとの行の一致は `internal/raw/enum_rows_test.go` が、生成された `XxxValues()` と実データを突き合わせて確かめる。列挙に値を足すと検査も追従するので、値は列挙の1か所にだけ書く。
  - 名指ししないなら表にする。値を足すのが raw の行1つで済む。表の型 `#X` と id の型 `#XId: #TableId` に分け、参照する欄から索引で引く。id の書式は表ごとに変えず `#TableId` 1つにそろえる。口径の `9mm` のために先頭の数字も許している。植生 `#Foliage` はタイルの気温の補正を引く鍵でしかないので表。
  - 表にした物の値を、ゲームのコードが名指ししたくなったら、列挙に戻す。表の id の型は別の型なので、異なる表の id の取り違えはコンパイルで止まる。型の無い文字列リテラルは暗黙に変換されるので、綴りの誤りは型で捕まらない。
- 行の id は表ごとに型を分ける。`#PropId: #EntityID @rawgen(defined)` のように、土台の `#EntityID` か `#TableId` を参照して `@rawgen(defined)` を付ける。生成器は `defined` の付いた定義を別名でなく新しい型 `type PropId EntityID` にする。行の `id` と、その表を参照する欄に同じ型を書く。
  - 複数の表が1つの id の空間を共有するなら、型も1つにする。最初の段の表の `#StartId`、中の段の表の `#StepId`、アイテムグループとアイテムコレクションの `#ItemGroupId`。
  - 型が1つに決まらない値は string のまま持ち、表を決めた所で変換する。間取りの絵のマス `maptemplate.MapCell`、地図の記号を施設や集落の id で引く所がそう。同じパッケージの中でも、表が1つに決まる欄は型を付ける。施設の絵の `ChunkTemplate.Facility` は `FacilityId` で持つ。
  - 開発用の道具 `internal/balance` やテストでの名指しは数えない。文字列の id で書く。生成される定数を使わなくても、Go が自前の型の定数で同じ値を名指しするなら名指しに数える。`#ConditionDeathCause` は `gc.DeathCause` の定数で名指しされるので列挙。
- 列挙は値の選言で書く。`"a" | "b"` は Go の `type X string` と定数と `Valid()` と `XValues()` になる。
  - 定数名は値をキャメルケースにしたもの。数字で始まる値には `N` を前置する。
  - 他の型の定数と名前がぶつかるときは `@rawgen(prefix)` で型名を前置する。
  - 数の列挙は `@rawgen(enum=float32)` のように土台の型を指定する。
- フィールドは `name!:` が必須、`name?:` が任意。任意は Go でポインタと `omitempty` になる。
  - `append` する配列は必須にしてポインタを避ける。単発の任意オブジェクトだけ任意にする。
- 定義は閉じている。未知のフィールドは検証で落ちる。

## 参照と重複

- 参照先の表ごとに `refs.cue` へ索引を置く。`_itemIDs: {for x in items {(x.id): true}}`。`items?: _` を最上位に宣言する。
  - `rawcheck.Validate` が省いた表を空の配列にして渡すので、表の有無は確かめない。`if items != _|_` で囲むと、どこかの行に違反があるだけで偽になり、索引が空になってほかの行を指す参照まで落ちる。
- 参照する側は通常フィールド `<field>_ref` で索引を引き、`@rawgen(-)` で Go から外す。無い id は undefined field で落ちる。
  - 任意フィールドは `if f != _|_ { f_ref: _xIDs[f] @rawgen(-) }`。
  - 配列は `parts_ref: [for x in parts {_bodyPartIDs[x]}] @rawgen(-)`。
- 検査は必ず通常フィールドに置く。隠しフィールド `_x` の失敗は検証で報告されない。
- 選択肢は `or()` の選言でなく索引の参照で引く。選言は実データで桁違いに遅い。
- 既定値の `*[] | _` は Go の `Unify` で落ちるので使わない。行の中の任意フィールドの省略は `if x != _|_` で判定する。
- 表が自分自身を参照する索引は、表の定義の中に置くと評価が循環する。`#Raws` の通常フィールドに置く。`tileSpawns_ref` が例。
- id の重複は `#Raws` に `<x>Ids_unique: {for i, x in xs {(x.id): i}} @rawgen(-)` を置く。同じ id に別の添字が入り、値の衝突で落ちる。
- 実体は生まれた行の id を、総称のコンポーネント `gc.Source[K]` を表の id の型で具体化した `gc.ItemSource`・`gc.PropSource` などに持つ。行を引くときはこれを読み、表を問わない `query.GetEntityID` は比べる所と並べる所だけに使う。
- 実体を生む表どうしは id を重ねない。`query.GetEntityID` で種類の違う実体を比べても行が1つに決まるようにする。生まれた行の id のコンポーネントを足したら `entitySourceIds_unique` に並べる。
- 複数の表の集計や件数など CUE で素直に書けない規則は Go の `raw.validateRules` に置く。

## 検証とテスト

- `rawcheck.Validate` は Go へ読み込んだ `Raws` を JSON にしてから検証する。TOML で省いた必須フィールドも Go のゼロ値として現れる。
- 違反は `*rawcheck.Error` で返る。`errors.As` で取り出し、`Paths()` で違反したパスを `assert.Equal` で固定する。文言では判定しない。
- 正と負の両方向をテストする。実データが通ることと、1か所壊したデータがそのパスで落ちることを確かめる。
- 参照と重複の規則を足したら `rawcheck/refs_test.go` の表に行を足す。
- 値ごとの行や欄を raw に持つ列挙を新しく足したら、`internal/raw/enum_rows_test.go` の表に行を足す。既にある列挙に値を足すときは、生成された値の一覧を読むので足さなくてよい。
