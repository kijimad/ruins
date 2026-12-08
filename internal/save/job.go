package save

// Job は保存か読み込みを区切った手順の列。呼ぶ側は1フレームに1回 Step を呼び、Done になるまで続ける。
// 手順のあいだで呼ぶ側がフレームを描けるので、重い保存や読み込みのあいだも待ちの表示を出せる。
// ワールドに触る段はその場で走らせ、触らない段は裏のゴルーチンで走らせて、終わるまで毎回確かめる。
// 裏の段のあいだはフレームが止まらないので、待ちの表示を動かせる。
// 手順が失敗すると、残りの手順を飛ばして終わり、Err がその失敗を返す
type Job struct {
	steps   []step
	next    int
	err     error
	running chan error
}

// step は手順の1段。background が真の段はワールドに触らないので、裏のゴルーチンで走らせてよい
type step struct {
	run        func() error
	background bool
}

// onMain はワールドに触る段を作る
func onMain(run func() error) step {
	return step{run: run}
}

// inBackground はワールドに触らない段を作る
func inBackground(run func() error) step {
	return step{run: run, background: true}
}

func newJob(steps ...step) *Job {
	return &Job{steps: steps}
}

// Step は手順を進める。ワールドに触る段はその場で走らせて次へ進む。触らない段は裏で始め、
// 終わっていれば次へ進む。終わっていれば何もしない
func (j *Job) Step() {
	if j.Done() {
		return
	}
	s := j.steps[j.next]
	if !s.background {
		j.finish(s.run())
		return
	}
	if j.running == nil {
		j.running = make(chan error, 1)
		go func(run func() error, done chan<- error) { done <- run() }(s.run, j.running)
		return
	}
	select {
	case err := <-j.running:
		j.running = nil
		j.finish(err)
	default:
	}
}

// finish は今の段を終え、失敗なら残りを飛ばす
func (j *Job) finish(err error) {
	if err != nil {
		j.err = err
		j.next = len(j.steps)
		return
	}
	j.next++
}

// Done は全ての手順を終えたか、失敗して止まったかを返す
func (j *Job) Done() bool {
	return j.next >= len(j.steps)
}

// Err は失敗した手順の error を返す。失敗していなければ nil
func (j *Job) Err() error {
	return j.err
}

// Run は残りの手順を全てその場で進め、失敗した手順の error を返す。裏で走らせている段があれば、その終わりを待つ
func (j *Job) Run() error {
	if j.running != nil {
		j.finish(<-j.running)
		j.running = nil
	}
	for !j.Done() {
		j.finish(j.steps[j.next].run())
	}
	return j.err
}
