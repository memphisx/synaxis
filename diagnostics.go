package main

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// Keep the diagnostic allowlist separate from configuration, accounts,
// commands and provider reports. This endpoint describes the serving replica.
func (a *accounts) diagnostics(internal string) http.HandlerFunc {
	started := time.Now()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if !authorized(r, internal) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || a.role(ctx, token) != "owner" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		}
		storage := "Local files"
		if a.db != nil {
			storage = "PostgreSQL"
		}
		if _, err := a.read(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		limit, _ := configuredHistoryLimit()
		json.NewEncoder(w).Encode(struct {
			HistoryLimit                         int
			Revision, Platform, Runtime, Storage string
			UptimeSeconds                        int64
		}{limit, buildRevision, runtime.GOOS + "/" + runtime.GOARCH, runtime.Version(), storage, int64(time.Since(started).Seconds())})
	}
}
