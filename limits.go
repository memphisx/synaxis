package main

type Limits struct {
	Mode       string
	CPUPercent int
	MemoryMiB  int
}

func (l Limits) validFor(mode string) bool {
	if l == (Limits{}) {
		return true
	}
	return (mode == "cgroup" || mode == "watchdog") && l.Mode == mode &&
		l.CPUPercent >= 0 && l.CPUPercent <= 102400 &&
		l.MemoryMiB >= 0 && l.MemoryMiB <= 16777216 &&
		(l.CPUPercent > 0 || l.MemoryMiB > 0)
}
