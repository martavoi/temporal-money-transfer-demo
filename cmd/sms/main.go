package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
)

type smsReq struct {
	TrackingRef string `json:"tracking_ref"`
	To          string `json:"to"`
	Message     string `json:"message"`
}

type trackingRefStore struct {
	mu sync.Mutex
	m  map[string]struct{}
}

func newTrackingRefStore() *trackingRefStore {
	return &trackingRefStore{m: map[string]struct{}{}}
}

func (s *trackingRefStore) seen(ref string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[ref]; ok {
		return true
	}
	s.m[ref] = struct{}{}
	return false
}

func main() {
	addr := os.Getenv("SMS_ADDR")
	if addr == "" {
		addr = ":8082"
	}

	refs := newTrackingRefStore()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sms", func(w http.ResponseWriter, r *http.Request) {
		var req smsReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.To == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if refs.seen(req.TrackingRef) {
			log.Printf("SMS duplicate tracking_ref=%s to=%s", req.TrackingRef, req.To)
			w.WriteHeader(http.StatusOK)
			return
		}
		log.Printf("SMS to %s tracking_ref=%s: %s", req.To, req.TrackingRef, req.Message)
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("sms listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
