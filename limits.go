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

// Change one controller at a time, so a failed write never partially applies
// a pair of requested limits. Zero removes the selected limit.
type adjustment struct {
	Field string
	Value int
}

func (a adjustment) allowed(s *Session, mode string) bool {
	if s == nil || s.Status != "running" {
		return false
	}
	if a.Field == "columns" {
		return a.Value >= 24 && a.Value <= 240
	}
	if mode != "watchdog" && !(mode == "cgroup" && s.Grouped) {
		return false
	}
	switch a.Field {
	case "cpu":
		return a.Value >= 0 && a.Value <= 102400
	case "memory":
		return a.Value >= 0 && a.Value <= 16777216
	}
	return false
}
