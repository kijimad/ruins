package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/engine/job"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

const saveDataVersion = "3.4.0"

const maxAutoSaves = 4

// autoSavePrefix はオートセーブスロット名の接頭辞
const autoSavePrefix = "auto_"

const defaultSaveDir = "./saves"

var (
	// errChecksumMissing はセーブデータにチェックサムが無いときに返す
	errChecksumMissing = errors.New("checksum field is missing: this save data is tampered or from an old version")
	// errChecksumMismatch はセーブデータのチェックサムが内容と一致しないときに返す
	errChecksumMismatch = errors.New("checksum mismatch")
	// errUnsupportedVersion はセーブデータのバージョンが現行と異なるときに返す
	errUnsupportedVersion = errors.New("unsupported save data version")
	// errPlayerNameNotFound はセーブデータにプレイヤー名が無いときに返す
	errPlayerNameNotFound = errors.New("player name not found in save data")
	// errSaveNotObject はセーブデータの先頭が JSON のオブジェクトでないときに返す
	errSaveNotObject = errors.New("save data is not a JSON object")
	// errAutoSave はオートセーブの保存に失敗したときに返す
	errAutoSave = errors.New("failed to auto save")
	// errNoSingleton は復元データにシングルトンが無いときに返す
	errNoSingleton = errors.New("restored data has no singleton entity that holds Dungeon")
	// errInvalidStageKey は復元したステージキーが不正なときに返す
	errInvalidStageKey = errors.New("restored stage key is invalid")
	// errInvalidHandSelection は復元した手持ち欄の選択が不正なときに返す
	errInvalidHandSelection = errors.New("restored hand selection is invalid")
)

// Option はSerializationManagerの設定を変更する関数
type Option func(*SerializationManager)

// WithSaveDir はセーブディレクトリを変更する
func WithSaveDir(dir string) Option {
	return func(sm *SerializationManager) {
		sm.saveDirectory = dir
	}
}

// SerializationManager は ark-serde ベースのワールドシリアライゼーションを管理する
type SerializationManager struct {
	saveDirectory string
}

// NewSerializationManager は新しいSerializationManagerを作成する
func NewSerializationManager(opts ...Option) (*SerializationManager, error) {
	sm := &SerializationManager{
		saveDirectory: defaultSaveDir,
	}
	for _, opt := range opts {
		opt(sm)
	}
	if err := sm.initImpl(); err != nil {
		return nil, err
	}
	return sm, nil
}

// GenerateWorldJSON はワールドからJSON文字列を生成する
func (sm *SerializationManager) GenerateWorldJSON(world w.World) (string, error) {
	worldJSON, err := serializeWorld(world)
	if err != nil {
		return "", fmt.Errorf("failed to serialize world: %w", err)
	}
	data, err := envelopeJSON(newEnvelope(world, worldJSON))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// newEnvelope はワールドの JSON をメタ情報で包む。メタ情報はワールドから読むので、ワールドに触る段で作る
func newEnvelope(world w.World, worldJSON []byte) *saveEnvelope {
	return &saveEnvelope{
		Version:    saveDataVersion,
		Timestamp:  time.Now(),
		PlayTime:   query.GetPlayTime(world).Elapsed(),
		PlayerName: extractPlayerName(world),
		World:      worldJSON,
	}
}

// envelopeJSON は包んだセーブに検査値を付けて JSON にする。ワールドに触らない
func envelopeJSON(env *saveEnvelope) ([]byte, error) {
	env.Checksum = checksumOf(env)

	// 字下げはしない。字下げの空白は JSON を約6割ふくらませ、整形と圧縮の時間を何倍にもする。
	// 読むときは zcat の出力を jq に通す
	data, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal save data: %w", err)
	}
	return data, nil
}

// storeSaveJSON はJSONを gzip 圧縮してスロットへ書き込む。保存先はプラットフォームごとに違うが、
// WASM の localStorage が容量に厳しいので全プラットフォーム共通で圧縮する。
func (sm *SerializationManager) storeSaveJSON(slotName string, jsonData []byte) error {
	compressed, err := gzipBytes(jsonData)
	if err != nil {
		return err
	}
	return sm.saveDataImpl(slotName, compressed)
}

// loadSaveJSON はスロットから読み込み圧縮を解いてJSONバイト列を返す。セーブを丸ごと読むときに使う。
// 見出しだけを読むときは readSaveHeader が圧縮を解きながら先頭だけを読む。
func (sm *SerializationManager) loadSaveJSON(slotName string) ([]byte, error) {
	data, err := sm.loadDataImpl(slotName)
	if err != nil {
		return nil, err
	}
	return gunzipBytes(data)
}

// SaveWorld はワールド全体をファイルに保存する
func (sm *SerializationManager) SaveWorld(world w.World, slotName string) error {
	return sm.SaveJob(world, slotName).Run()
}

// SaveJob はワールドをスロットへ保存する手順の列を返す。ワールドの JSON 化はワールドに触るのでその場で、
// 検査値を付けた JSON 化・圧縮・書き込みはバイト列だけを扱うので裏で走らせる
func (sm *SerializationManager) SaveJob(world w.World, slotName string) *job.Job {
	return job.New(sm.saveSteps(world, slotName)...)
}

func (sm *SerializationManager) saveSteps(world w.World, slotName string) []job.Step {
	var env *saveEnvelope
	var data []byte
	return []job.Step{
		job.OnMain(func() error {
			worldJSON, err := serializeWorld(world)
			if err != nil {
				return fmt.Errorf("failed to serialize world: %w", err)
			}
			env = newEnvelope(world, worldJSON)
			return nil
		}),
		job.InBackground(func() error {
			var err error
			data, err = envelopeJSON(env)
			return err
		}),
		job.InBackground(func() error {
			var err error
			data, err = gzipBytes(data)
			return err
		}),
		job.InBackground(func() error {
			return sm.saveDataImpl(slotName, data)
		}),
	}
}

// LoadWorldJSON はJSON文字列をファイルから読み込む
func (sm *SerializationManager) LoadWorldJSON(slotName string) (string, error) {
	data, err := sm.loadSaveJSON(slotName)
	if err != nil {
		return "", fmt.Errorf("failed to load save data: %w", err)
	}
	return string(data), nil
}

// RestoreWorldFromJSON はJSON文字列からワールドを復元する
func (sm *SerializationManager) RestoreWorldFromJSON(world w.World, jsonData string) error {
	env, err := parseSave([]byte(jsonData))
	if err != nil {
		return err
	}
	if err := probeRestore(world.Resources.Config, env); err != nil {
		return err
	}
	return restoreInto(world, env.World, env.PlayTime)
}

// parseSave はセーブの JSON を読み、検査値と版を確かめる
func parseSave(data []byte) (*saveEnvelope, error) {
	var env saveEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("failed to unmarshal save data: %w", err)
	}
	if err := validateChecksum(&env); err != nil {
		return nil, fmt.Errorf("save data validation failed: %w", err)
	}
	if env.Version != saveDataVersion {
		return nil, fmt.Errorf("%w: %s", errUnsupportedVersion, env.Version)
	}
	return &env, nil
}

// probeRestore は本番ワールドを壊す前に、使い捨ての probe ワールドで復元の全工程を確かめる。
// ark-serde の Deserialize はリセット済みワールドを要求し、途中で失敗しても巻き戻せない。
// 先に probe を通し、成功したときだけ本番ワールドへ適用することで、ロード失敗時も
// 本番ワールドを無傷で残し、呼び出し側がアプリを継続できるようにする。
// 復元を2回走らせるコストは、ロードがゲーム開始時の1回きりの操作なので許容する
func probeRestore(cfg *config.Config, env *saveEnvelope) error {
	probe, err := w.InitWorld(&gc.Components{}, cfg)
	if err != nil {
		return fmt.Errorf("failed to create probe world: %w", err)
	}
	return restoreInto(probe, env.World, env.PlayTime)
}

// restoreInto はリセット済みワールドへ復元の全工程を適用する。deserialize は事前の
// world.ECS.Reset() を要求する。probe と本番ワールドの両方でこの手順を共有する。
func restoreInto(world w.World, worldJSON []byte, playTime time.Duration) error {
	// ark-serdeのDeserializeはリセット済みワールドを要求する
	world.ECS.Reset()

	if err := deserializeWorld(world, worldJSON); err != nil {
		return fmt.Errorf("failed to restore world data: %w", err)
	}

	// スキップした一時コンポーネントとシングルトン参照を再確立する
	if err := reestablishSingleton(world, playTime); err != nil {
		return fmt.Errorf("failed to reestablish singleton: %w", err)
	}

	// 信頼境界。復元したステージキーと手持ち欄の選択の整合を検査する
	if err := validateStages(world); err != nil {
		return fmt.Errorf("failed to validate stages: %w", err)
	}
	if err := validateHandSelection(world); err != nil {
		return fmt.Errorf("failed to validate hand selection: %w", err)
	}
	return nil
}

// LoadWorld はファイルからワールドを復元する
func (sm *SerializationManager) LoadWorld(world w.World, slotName string) error {
	return sm.LoadJob(world, slotName).Run()
}

// LoadJob はスロットからワールドを復元する手順の列を返す。読んで展開・検査・probe での復元は本番のワールドに
// 触らないので裏で走らせ、本番の復元だけをその場で行う。probe は本番と別のワールドなので並行しても本番に触らない
func (sm *SerializationManager) LoadJob(world w.World, slotName string) *job.Job {
	var data []byte
	var env *saveEnvelope
	return job.New(
		job.InBackground(func() error {
			var err error
			data, err = sm.loadSaveJSON(slotName)
			if err != nil {
				return fmt.Errorf("failed to load save data: %w", err)
			}
			return nil
		}),
		job.InBackground(func() error {
			var err error
			env, err = parseSave(data)
			return err
		}),
		job.InBackground(func() error {
			return probeRestore(world.Resources.Config, env)
		}),
		job.OnMain(func() error {
			return restoreInto(world, env.World, env.PlayTime)
		}),
	)
}

// SaveFileExists はセーブファイルが存在するかチェックする
func (sm *SerializationManager) SaveFileExists(slotName string) bool {
	return sm.saveFileExistsImpl(slotName)
}

// saveHeader はセーブの見出し。saveEnvelope のうち世界の本体より前に書かれる欄を持つ
type saveHeader struct {
	Timestamp  time.Time
	PlayTime   time.Duration
	PlayerName string
}

// readSaveHeader はセーブの見出しを読む。gzip を展開しながら先頭から読み、世界の本体の欄に着いたら止める。
// saveEnvelope は世界の本体を最後に書くので、一覧を出すたびにセーブを丸ごと展開しない
func (sm *SerializationManager) readSaveHeader(slotName string) (saveHeader, error) {
	data, err := sm.loadDataImpl(slotName)
	if err != nil {
		return saveHeader{}, err
	}
	gr, err := gunzipReader(data)
	if err != nil {
		return saveHeader{}, err
	}
	defer func() { _ = gr.Close() }()
	dec := json.NewDecoder(gr)
	tok, err := dec.Token()
	if err != nil {
		return saveHeader{}, fmt.Errorf("failed to parse save data: %w", err)
	}
	if tok != json.Delim('{') {
		return saveHeader{}, fmt.Errorf("failed to parse save data: %w", errSaveNotObject)
	}
	var h saveHeader
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return saveHeader{}, fmt.Errorf("failed to parse save data: %w", err)
		}
		switch tok {
		case "timestamp":
			err = dec.Decode(&h.Timestamp)
		case "playTime":
			err = dec.Decode(&h.PlayTime)
		case "playerName":
			err = dec.Decode(&h.PlayerName)
		case "world":
			return h, nil
		default:
			var skip json.RawMessage
			err = dec.Decode(&skip)
		}
		if err != nil {
			return saveHeader{}, fmt.Errorf("failed to parse save data: %w", err)
		}
	}
	return h, nil
}

// GetSaveFileTimestamp はセーブファイルのタイムスタンプを取得する。見出しだけを読む
func (sm *SerializationManager) GetSaveFileTimestamp(slotName string) (time.Time, error) {
	h, err := sm.readSaveHeader(slotName)
	if err != nil {
		return time.Time{}, err
	}
	return h.Timestamp, nil
}

// ListSaves はセーブデータの一覧を新しい順に返す
func (sm *SerializationManager) ListSaves() ([]string, error) {
	names, err := sm.listSavesImpl()
	if err != nil {
		return nil, err
	}

	// タイムスタンプを取得できたもののみ返す
	var valid []string
	timestamps := make(map[string]time.Time, len(names))
	for _, name := range names {
		ts, err := sm.GetSaveFileTimestamp(name)
		if err != nil {
			continue
		}
		valid = append(valid, name)
		timestamps[name] = ts
	}

	slices.SortFunc(valid, func(a, b string) int {
		return timestamps[b].Compare(timestamps[a])
	})
	return valid, nil
}

// ListAutoSaves はオートセーブスロット名の一覧を返す。
func (sm *SerializationManager) ListAutoSaves() ([]string, error) {
	saves, err := sm.ListSaves()
	if err != nil {
		return nil, err
	}
	var autoSaves []string
	for _, name := range saves {
		if strings.HasPrefix(name, autoSavePrefix) {
			autoSaves = append(autoSaves, name)
		}
	}
	return autoSaves, nil
}

// AutoSave はオートセーブを実行する。
// スロット名の生成、保存、古いオートセーブのローテーションを一括で行う。
func (sm *SerializationManager) AutoSave(world w.World) error {
	return sm.AutoSaveJob(world).Run()
}

// AutoSaveJob はオートセーブの手順の列を返す。保存の手順に、古いオートセーブを消す手順を足す
func (sm *SerializationManager) AutoSaveJob(world w.World) *job.Job {
	slotName := fmt.Sprintf("%s%d", autoSavePrefix, time.Now().UnixNano())
	wrap := func(err error) error { return fmt.Errorf("%w: %w", errAutoSave, err) }
	saves := sm.saveSteps(world, slotName)
	steps := make([]job.Step, 0, len(saves)+1)
	for _, s := range saves {
		steps = append(steps, s.WrapErr(wrap))
	}
	steps = append(steps, job.InBackground(func() error {
		if err := sm.rotateAutoSaves(); err != nil {
			return fmt.Errorf("failed to delete old auto save: %w", err)
		}
		return nil
	}))
	return job.New(steps...)
}

// rotateAutoSaves はオートセーブを最大件数まで削減する。
// 古い順に削除して maxAutoSaves 件を保持する。
func (sm *SerializationManager) rotateAutoSaves() error {
	autoSaves, err := sm.ListAutoSaves()
	if err != nil {
		return err
	}

	if len(autoSaves) <= maxAutoSaves {
		return nil
	}

	for _, name := range autoSaves[maxAutoSaves:] {
		if err := sm.deleteSaveImpl(name); err != nil {
			return fmt.Errorf("failed to prune auto save %s: %w", name, err)
		}
	}
	return nil
}

// GetSavePlayerName はセーブデータからプレイヤー名を取得する。見出しだけを読む
func (sm *SerializationManager) GetSavePlayerName(slotName string) (string, error) {
	h, err := sm.readSaveHeader(slotName)
	if err != nil {
		return "", err
	}
	if h.PlayerName == "" {
		return "", errPlayerNameNotFound
	}
	return h.PlayerName, nil
}

// GetSavePlayTime はセーブデータから累積プレイ実時間を取得する。見出しだけを読む。
// 0は新規開始直後の正常値なのでエラー扱いにしない
func (sm *SerializationManager) GetSavePlayTime(slotName string) (time.Duration, error) {
	h, err := sm.readSaveHeader(slotName)
	if err != nil {
		return 0, err
	}
	return h.PlayTime, nil
}

// validateChecksum はセーブデータのチェックサムを検証する
func validateChecksum(env *saveEnvelope) error {
	if env.Checksum == "" {
		return errChecksumMissing
	}
	expected := checksumOf(env)
	if env.Checksum != expected {
		return fmt.Errorf("%w: expected %s, got %s; data may be tampered",
			errChecksumMismatch, expected, env.Checksum)
	}
	return nil
}
