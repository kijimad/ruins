package job

import (
	"errors"
	"fmt"
	"runtime/debug"
	"time"
)

// runPollInterval は Run が非同期ステップの終わりを確かめる間隔
const runPollInterval = time.Millisecond

// errPanicked は非同期ステップが panic したときの失敗
var errPanicked = errors.New("async step panicked")

// Job は重い処理をステップに区切ったジョブ。呼ぶ側は1フレームに1回 Step を呼び、終わるまで続ける。ステップが失敗すると、残りのステップを飛ばして終わる
type Job struct {
	steps []Step
	err   error
}

// Step はジョブの1ステップ。Sync か Async で作る。ステップは内側に進み具合を持つので、1つのジョブで1回だけ使う
type Step struct {
	// poll はステップを1回進め、ステップを終えたかと失敗を返す
	poll func() (done bool, err error)
}

// Sync は同期ステップを作る。ゲームループのゴルーチンで、進めたその場で最後まで実行する
func Sync(run func() error) Step {
	return Step{poll: func() (bool, error) {
		return true, run()
	}}
}

// Async は非同期ステップを作る。最初に進めたとき専用のゴルーチンで実行し始め、以後は終わったかを確かめる。
// 非同期ステップは、同じあいだにゲームループのゴルーチンが触るものに触らない
func Async(run func() error) Step {
	var result chan error
	return Step{poll: func() (bool, error) {
		if result == nil {
			ch := make(chan error, 1)
			go func() {
				// ゲームループのゴルーチンの recover が届かないので、ここで拾ってステップの失敗として返す
				defer func() {
					if r := recover(); r != nil {
						ch <- fmt.Errorf("%w: %v\n%s", errPanicked, r, debug.Stack())
					}
				}()
				ch <- run()
			}()
			result = ch
		}
		select {
		case err := <-result:
			return true, err
		default:
			return false, nil
		}
	}}
}

// New は steps を順に進めるジョブを作る
func New(steps ...Step) *Job {
	return &Job{steps: steps}
}

// Step は先頭のステップを1回進め、全てのステップを終えたか失敗して止まったかと、失敗したステップの error を返す。
// 先頭のステップを終えたら外し、失敗なら残りを捨てる。失敗のあとは呼ぶたびに同じ失敗を返す。非同期ステップが終わっていなければ待たずに返る
func (j *Job) Step() (done bool, err error) {
	if len(j.steps) == 0 {
		return true, j.err
	}
	stepDone, err := j.steps[0].poll()
	if err != nil {
		j.err = err
		j.steps = nil
		return true, err
	}
	if stepDone {
		// 元の配列に残ると、終えたステップが捕まえた値をジョブが消えるまで回収できない
		j.steps[0] = Step{}
		j.steps = j.steps[1:]
	}
	return len(j.steps) == 0, nil
}

// Run は残りのステップを全て終えるまで Step を繰り返し、失敗したステップの error を返す。
// 非同期ステップが終わるのを、time.Sleep を挟んで待つ。画面を止めてよいテストで使う
func (j *Job) Run() error {
	for {
		done, err := j.Step()
		if done {
			return err
		}
		time.Sleep(runPollInterval)
	}
}
