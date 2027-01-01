package cmd

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kijimaD/ruins/internal/overworld/macroplan"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

// macroPNGApp は runMacroPNG を Action に持つ単体の cli.Command を返す。
// パッケージ変数 CmdMacroPNG を直接 Run すると実行ごとの状態が共有されるため、テストごとに新規に作る。
func macroPNGApp() *cli.Command {
	return &cli.Command{
		Name: "macropng",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: outFlag},
			&cli.Uint64Flag{Name: seedFlag},
			&cli.IntFlag{Name: bandsFlag, Value: 4},
			&cli.IntFlag{Name: cellPxFlag, Value: 4},
			&cli.StringFlag{Name: layerFlag, Value: string(macroplan.LayerBiome)},
		},
		Action: runMacroPNG,
	}
}

func TestRunMacroPNG_テストのrawと同じ広域の表をPNGに書きseedと出力先を表示する(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		args  []string
		layer macroplan.Layer
	}{
		{"塗り分けを省くと生物群系で塗る", nil, macroplan.LayerBiome},
		{"資源の濃さで塗る", []string{"--layer", "resource"}, macroplan.LayerResource},
		{"リージョンで塗る", []string{"--layer", "region"}, macroplan.LayerRegion},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := filepath.Join(t.TempDir(), "out.png")
			var buf bytes.Buffer
			app := macroPNGApp()
			app.Writer = &buf
			args := append([]string{"macropng", "--seed", "7", "--bands", "2", "--cell-px", "1", "--out", out}, tt.args...)
			require.NoError(t, app.Run(context.Background(), args))
			assert.Equal(t, "seed: 7\nout: "+out+"\n", buf.String())

			f, err := os.Open(out)
			require.NoError(t, err)
			defer func() { _ = f.Close() }()
			got, err := png.Decode(f)
			require.NoError(t, err)

			want := macroplan.Render(testutil.InitTestWorld(t).Resources.RawMaster, 7, 2, 1, tt.layer)
			assert.Equal(t, want.Bounds(), got.Bounds())
			assert.Equal(t, want.Pix, imageRGBA(got).Pix)
		})
	}
}

func TestRunMacroPNG_範囲の外の引数はエラー(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		args []string
	}{
		{"帯の数が0", []string{"--bands", "0"}},
		{"帯の数が上限を超える", []string{"--bands", "21"}},
		{"1マスの画素が0", []string{"--cell-px", "0"}},
		{"1マスの画素が大きすぎる", []string{"--cell-px", "17"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"macropng", "--out", filepath.Join(t.TempDir(), "x.png")}, tt.args...)
			require.ErrorIs(t, macroPNGApp().Run(context.Background(), args), errMacroRange)
		})
	}
}

func TestRunMacroPNG_知らない塗り分けはエラー(t *testing.T) {
	t.Parallel()

	args := []string{"macropng", "--out", filepath.Join(t.TempDir(), "x.png"), "--layer", "unknown"}
	require.ErrorIs(t, macroPNGApp().Run(context.Background(), args), errMacroLayer)
}
