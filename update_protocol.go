package main

import "time"

type updateEvent struct {
	At               time.Time
	From, To, Result string
}
type updateStatus struct {
	Policy                             string
	Development, Pending, Draining     bool
	Available, Latest, Target, Problem string
	Checked                            time.Time     `json:",omitzero"`
	History                            []updateEvent `json:",omitempty"`
}

func (u *updateStatus) accepts(action string) bool {
	return u != nil && !u.Development && !u.Draining && !u.Pending && (u.Policy == "managed" || u.Policy == "automatic") && (action == "check" || u.Available != "" && action == "install:"+u.Available)
}

func (c Command) needsIdleUpdater() bool {
	return c.Action == "start" || c.Action == "profile-login" && c.Operation == "begin" || c.Action == "edit-profile" || c.Action == "check-profile"
}

type harnessUpdate struct {
	Tool, Message string
	Running       bool
}
