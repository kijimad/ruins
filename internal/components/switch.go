package components

// ItemSwitch は持ち物の点け消しの状態。持ち物の「使う」で点け消しし、オフの間は働かない
type ItemSwitch struct {
	On bool
}

// FacilitySwitch は車体の設備の点け消しの状態。設備画面で点け消しし、オフの間は働かない。外すとオフになる
type FacilitySwitch struct {
	On bool
}
