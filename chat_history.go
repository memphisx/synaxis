package main

import "time"

const chatBlock = 128 << 10

// Owner-only page. It must never be embedded in a broadcast Node.
type chatPage struct {
	ID, Request, Parent, Prompt string
	Index                       int
	Data                        []byte
	Last, Missing               bool
	Until                       time.Time
}
