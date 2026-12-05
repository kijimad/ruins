package vrt

import (
	"os"
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
)

// TestMain はこのパッケージのテストのエントリ。実処理は testutil.RunTestMain が持つ
func TestMain(m *testing.M) {
	os.Exit(testutil.RunTestMain(m))
}
