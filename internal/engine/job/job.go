package job

// Job は重い処理を区切った手順の列。呼ぶ側は1フレームに1回 Step を呼び、終わるまで続ける。
// 裏の段のあいだはフレームが止まらないので、待ちの表示を動かせる。手順が失敗すると、残りの手順を飛ばして終わる
type Job struct {
	steps []Step
	err   error
}

// Step は手順の1段。段を終えたかと失敗を返す。wait が真なら段を終えるまで待つ。
// 段は内側に進み具合を持つので、1つの列で1回だけ使う
type Step func(wait bool) (done bool, err error)

// OnMain はワールドに触る段を作る。呼ばれたその場で走り終える
func OnMain(run func() error) Step {
	return func(bool) (bool, error) {
		return true, run()
	}
}

// InBackground はワールドに触らない段を作る。最初に呼ばれたとき裏のゴルーチンで走らせ始め、以後は終わったかを確かめる
func InBackground(run func() error) Step {
	var result chan error
	return func(wait bool) (bool, error) {
		if result == nil {
			ch := make(chan error, 1)
			go func() { ch <- run() }()
			result = ch
		}
		if wait {
			return true, <-result
		}
		select {
		case err := <-result:
			return true, err
		default:
			return false, nil
		}
	}
}

// New は steps を順に進める手順の列を作る
func New(steps ...Step) *Job {
	return &Job{steps: steps}
}

// Step は先頭の段を1回進め、全ての手順を終えたか失敗して止まったかと、失敗した手順の error を返す。
// 裏の段が終わっていなければ待たずに返る
func (j *Job) Step() (done bool, err error) {
	return j.advance(false)
}

// Run は残りの手順を全てその場で進め、失敗した手順の error を返す。裏の段はその終わりを待つ
func (j *Job) Run() error {
	for {
		if done, err := j.advance(true); done {
			return err
		}
	}
}

// advance は先頭の段を進め、終えた段を列から外す。失敗なら残りを捨てる
func (j *Job) advance(wait bool) (bool, error) {
	if len(j.steps) == 0 {
		return true, j.err
	}
	stepDone, err := j.steps[0](wait)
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
