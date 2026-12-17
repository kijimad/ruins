package flakereport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// cause は失敗の型
type cause string

const (
	causeRunnerLost cause = "runner lost"
	causeShutdown   cause = "shutdown"
	causeTest       cause = "test"
	causeOther      cause = "other"
)

type step struct {
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
}

// job は jobs API の要素のうち集計に使う欄
type job struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Conclusion  string    `json:"conclusion"`
	CompletedAt time.Time `json:"completed_at"`
	HTMLURL     string    `json:"html_url"`
	HeadBranch  string    `json:"head_branch"`
	Steps       []step    `json:"steps"`
	Annotations []struct {
		Message string `json:"message"`
	} `json:"annotations"`
}

// record は集計の単位にする1つのジョブの試行
type record struct {
	job
	failed      bool
	cause       cause
	failedStep  string
	hasLog      bool
	annotations []string
	signatures  []signature
}

// load は dir の jobs.jsonl を読み、失敗したジョブには注記とログから型と signature を付ける。
// 成功と失敗のどちらでもないジョブは返さない。
func load(dir string) ([]*record, error) {
	f, err := os.Open(filepath.Join(dir, "jobs.jsonl"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var records []*record
	seen := map[int64]bool{}
	dec := json.NewDecoder(f)
	for {
		var j job
		if err := dec.Decode(&j); errors.Is(err, io.EOF) {
			return records, nil
		} else if err != nil {
			return nil, fmt.Errorf("jobs.jsonl: %w", err)
		}
		if seen[j.ID] {
			continue
		}
		seen[j.ID] = true
		switch j.Conclusion {
		case "success":
			records = append(records, &record{job: j})
		case "failure", "timed_out":
			r, err := loadFailure(dir, j)
			if err != nil {
				return nil, err
			}
			records = append(records, r)
		}
	}
}

func loadFailure(dir string, j job) (*record, error) {
	sigs, hasLog, err := readSignatures(filepath.Join(dir, "logs", strconv.FormatInt(j.ID, 10)+".log"))
	if err != nil {
		return nil, err
	}
	anns := make([]string, 0, len(j.Annotations))
	for _, a := range j.Annotations {
		anns = append(anns, a.Message)
	}
	// 通信切れのジョブは動いていた step の結論が空や cancelled のまま残るので、failure に限らず探す
	failedStep := ""
	for _, s := range j.Steps {
		if s.Conclusion != "success" && s.Conclusion != "skipped" {
			failedStep = s.Name
			break
		}
	}
	return &record{
		job:         j,
		failed:      true,
		cause:       classify(anns, sigs),
		failedStep:  failedStep,
		hasLog:      hasLog,
		annotations: anns,
		signatures:  sigs,
	}, nil
}

// readSignatures はログを読む。ログが無ければ found を false にして返す
func readSignatures(path string) (sigs []signature, found bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	sigs, err = parseLog(f)
	return sigs, true, err
}

// classify は注記と signature から失敗の型を決める。
// 通信切れと停止はテストの出力が途中で切れるので、ログより注記を先に見る。
func classify(anns []string, sigs []signature) cause {
	for _, a := range anns {
		if strings.Contains(a, "lost communication with the server") {
			return causeRunnerLost
		}
	}
	for _, a := range anns {
		if strings.Contains(a, "received a shutdown signal") || strings.Contains(a, "exit code 143") {
			return causeShutdown
		}
	}
	if len(sigs) > 0 {
		return causeTest
	}
	return causeOther
}
