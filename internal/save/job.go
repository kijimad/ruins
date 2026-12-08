package save

// Job は保存か読み込みを区切った手順の列。Step を呼ぶたびに手順を1つ進める。
// 手順のあいだで呼ぶ側がフレームを描けるので、重い保存や読み込みのあいだも進み具合を出せる。
// 手順が失敗すると、残りの手順を飛ばして終わり、Err がその失敗を返す
type Job struct {
	steps []func() error
	next  int
	err   error
}

func newJob(steps ...func() error) *Job {
	return &Job{steps: steps}
}

// Step は次の手順を1つ進める。終わっていれば何もしない
func (j *Job) Step() {
	if j.Done() {
		return
	}
	if err := j.steps[j.next](); err != nil {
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

// Ratio は終えた手順の割合を 0 から 1 で返す
func (j *Job) Ratio() float64 {
	if len(j.steps) == 0 {
		return 1
	}
	return float64(j.next) / float64(len(j.steps))
}

// Run は残りの手順を全て進め、失敗した手順の error を返す
func (j *Job) Run() error {
	for !j.Done() {
		j.Step()
	}
	return j.err
}
