package job

import "time"

// runPollInterval は Run が段のゴルーチンの終わりを確かめる間隔
const runPollInterval = time.Millisecond

// Job は重い処理を区切った手順の列。呼ぶ側は1フレームに1回 Step を呼び、終わるまで続ける。手順が失敗すると、残りの手順を飛ばして終わる
type Job struct {
	steps []Step
	err   error
}

// Step は手順の1段。Sync か Async で作る。段は内側に進み具合を持つので、1つの列で1回だけ使う
type Step struct {
	// poll は段を1回進め、段を終えたかと失敗を返す
	poll func() (done bool, err error)
}

// Sync はゲームループのゴルーチンで実行する段を作る。進めたら、その場で最後まで実行する
func Sync(run func() error) Step {
	return Step{poll: func() (bool, error) {
		return true, run()
	}}
}

// Async は段のゴルーチンで実行する段を作る。最初に進めたときゴルーチンを始め、以後は終わったかを確かめる。
// 段は、同じあいだにゲームループのゴルーチンが触るものに触らない。保存の段は自分のバイト列だけを触り、
// 新規開始の生成はゲームループのゴルーチンが触らないあいだのワールドを触る
func Async(run func() error) Step {
	var result chan error
	return Step{poll: func() (bool, error) {
		if result == nil {
			ch := make(chan error, 1)
			go func() { ch <- run() }()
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

// New は steps を順に進める手順の列を作る
func New(steps ...Step) *Job {
	return &Job{steps: steps}
}

// Step は先頭の段を1回進め、全ての手順を終えたか失敗して止まったかと、失敗した手順の error を返す。
// 先頭の段を終えたら列から外し、失敗なら残りを捨てる。段のゴルーチンが終わっていなければ待たずに返る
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
		j.steps = j.steps[1:]
	}
	return len(j.steps) == 0, nil
}

// Run は残りの手順を全て終えるまで Step を繰り返し、失敗した手順の error を返す。
// 段のゴルーチンが終わるのを、少しずつ寝ながら待つ。画面を止めてよいテストのための入口
func (j *Job) Run() error {
	for {
		done, err := j.Step()
		if done {
			return err
		}
		time.Sleep(runPollInterval)
	}
}
