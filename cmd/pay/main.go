package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

type state string

const (
	reserved  state = "reserved"
	confirmed state = "confirmed"
	released  state = "released"
)

type store struct {
	mu sync.Mutex
	m  map[string]state
}

func newStore() *store { return &store{m: map[string]state{}} }

func (s *store) get(id string) (state, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[id]
	return v, ok
}

func (s *store) set(id string, st state) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = st
}

type reserveReq struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
}

type idReq struct {
	ID string `json:"id"`
}

func main() {
	addr := os.Getenv("PAY_ADDR")
	if addr == "" {
		addr = ":8081"
	}

	s := newStore()
	mux := http.NewServeMux()

	mux.HandleFunc("POST /reserve", func(w http.ResponseWriter, r *http.Request) {
		var req reserveReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" || req.Amount <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if _, ok := s.get(req.ID); ok {
			w.WriteHeader(http.StatusOK)
			return
		}
		s.set(req.ID, reserved)
		log.Printf("reserve %s amount=%d", req.ID, req.Amount)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /confirm", func(w http.ResponseWriter, r *http.Request) {
		var req idReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		st, ok := s.get(req.ID)
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if st == confirmed {
			http.Error(w, "already confirmed", http.StatusConflict)
			return
		}
		s.set(req.ID, confirmed)
		log.Printf("confirm %s", req.ID)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /release", func(w http.ResponseWriter, r *http.Request) {
		var req idReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		s.set(req.ID, released)
		log.Printf("release %s", req.ID)
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("pay listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
