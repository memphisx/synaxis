package main

import "time"

const chatBlock = 128 << 10

// Owner-only page. It must never be embedded in a broadcast Node.
type chatPage struct {
	Version                     string `json:",omitempty"`
	ID, Request, Parent, Prompt string
	Index                       int
	Data                        []byte
	Last, Missing               bool
	Until                       time.Time
}

func livePages(pages []*chatPage) []*chatPage {
	var live []*chatPage
	now := time.Now()
	for _, p := range pages {
		if p != nil && now.Before(p.Until) {
			live = appendPage(live, p)
		}
	}
	return live
}
func appendPage(pages []*chatPage, p *chatPage) []*chatPage {
	// One response per device request. Never accumulate a whole transcript in
	// the shared frame while a browser is disconnected.
	if len(pages) >= 4 {
		pages = pages[len(pages)-3:]
	}
	return append(pages, p)
}
