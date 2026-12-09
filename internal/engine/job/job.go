package job

// Job は重い処理を区切った手順の列。呼ぶ側は1フレームに1回 Step を呼び、終わるまで続ける。
// ワールドに触る段はその場で走らせ、触らない段は裏のゴルーチンで走らせて、終わるまで毎回確かめる。
// 裏の段のあいだはフレームが止まらないので、待ちの表示を動かせる。
// 手順が失敗すると、残りの手順を飛ばして終わる
type Job struct {
	steps   []Step
	running chan error
	err     error
}

// Step は手順の1段。background が真の段はワールドに触らないので、裏のゴルーチンで走らせてよい
type Step struct {
	run        func() error
	background bool
}

// OnMain はワールドに触る段を作る
func OnMain(run func() error) Step {
	return Step{run: run}
}

// InBackground はワールドに触らない段を作る
func InBackground(run func() error) Step {
	return Step{run: run, background: true}
}

// New は steps を順に進める手順の列を作る
func New(steps ...Step) *Job {
	return &Job{steps: steps}
}

// Step は手順を1つ進め、全ての手順を終えたか失敗して止まったかと、失敗した手順の error を返す。
// ワールドに触る段はその場で走らせる。触らない段は裏で始め、終わっていれば次へ進む
func (j *Job) Step() (done bool, err error) {
	if len(j.steps) == 0 {
		return true, j.err
	}
	s := j.steps[0]
	switch {
	case !s.background:
		j.finish(s.run())
	case j.running == nil:
		j.running = make(chan error, 1)
		go func(run func() error, result chan<- error) { result <- run() }(s.run, j.running)
	default:
		select {
		case err := <-j.running:
			j.running = nil
			j.finish(err)
		default:
		}
	}
	return len(j.steps) == 0, j.err
}

// Run は残りの手順を全てその場で進め、失敗した手順の error を返す。裏で走らせている段があれば、その終わりを待つ
func (j *Job) Run() error {
	if j.running != nil {
		j.finish(<-j.running)
		j.running = nil
	}
	for len(j.steps) > 0 {
		j.finish(j.steps[0].run())
	}
	return j.err
}

// finish は先頭の段を終え、失敗なら残りを捨てる
func (j *Job) finish(err error) {
	if err != nil {
		j.err = err
		j.steps = nil
		return
	}
	j.steps = j.steps[1:]
}
