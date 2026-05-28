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
	deposited state = "deposited"
	released  state = "released"
	refunded  state = "refunded"
)

type transfer struct {
	From   string
	To     string
	Amount int64
	State  state
}

type transferStore struct {
	mu sync.Mutex
	m  map[string]transfer
}

func newTransferStore() *transferStore {
	return &transferStore{m: map[string]transfer{}}
}

func (s *transferStore) get(id string) (transfer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[id]
	return v, ok
}

func (s *transferStore) set(id string, t transfer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = t
}

type ledger struct {
	mu       sync.Mutex
	balances map[string]int64
}

func newLedger() *ledger {
	return &ledger{balances: map[string]int64{
		"acct-1": 10_000,
		"acct-2": 0,
	}}
}

func (l *ledger) balance(id string) (int64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.balances[id]
	return b, ok
}

func (l *ledger) hold(from string, amount int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.balances[from]
	if !ok {
		return errUnknownAccount
	}
	if b < amount {
		return errInsufficientFunds
	}
	l.balances[from] -= amount
	return nil
}

func (l *ledger) releaseHold(from string, amount int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.balances[from]; !ok {
		return errUnknownAccount
	}
	l.balances[from] += amount
	return nil
}

func (l *ledger) deposit(to string, amount int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.balances[to]; !ok {
		return errUnknownAccount
	}
	l.balances[to] += amount
	return nil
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

type reserveReq struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
	Amount      int64  `json:"amount"`
}

type confirmReq struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
}

type depositReq struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	To          string `json:"to"`
	Amount      int64  `json:"amount"`
}

type transferReq struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
	Amount      int64  `json:"amount"`
}

type accountResp struct {
	ID      string `json:"id"`
	Balance int64  `json:"balance"`
}

var (
	errUnknownAccount     = &httpError{msg: "unknown account", code: http.StatusBadRequest}
	errInsufficientFunds  = &httpError{msg: "insufficient funds", code: http.StatusBadRequest}
	errInvalidState       = &httpError{msg: "invalid transfer state", code: http.StatusConflict}
	errTransferNotFound   = &httpError{msg: "transfer not found", code: http.StatusNotFound}
)

type httpError struct {
	msg  string
	code int
}

func (e *httpError) Error() string { return e.msg }

func writeHTTPError(w http.ResponseWriter, err error) {
	if he, ok := err.(*httpError); ok {
		http.Error(w, he.msg, he.code)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func main() {
	addr := os.Getenv("PAY_ADDR")
	if addr == "" {
		addr = ":8081"
	}

	transfers := newTransferStore()
	refs := newTrackingRefStore()
	accounts := newLedger()
	mux := http.NewServeMux()

	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		bal, ok := accounts.balance(id)
		if !ok {
			http.Error(w, "unknown account", http.StatusNotFound)
			return
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(accountResp{ID: id, Balance: bal})
	})

	mux.HandleFunc("POST /reserve", func(w http.ResponseWriter, r *http.Request) {
		var req reserveReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.ID == "" || req.From == "" || req.Amount <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if refs.seen(req.TrackingRef) {
			log.Printf("reserve duplicate tracking_ref=%s transfer=%s", req.TrackingRef, req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		if existing, exists := transfers.get(req.ID); exists {
			if existing.State == reserved {
				log.Printf("reserve already exists transfer=%s", req.ID)
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Error(w, "transfer already exists", http.StatusConflict)
			return
		}
		if err := accounts.hold(req.From, req.Amount); err != nil {
			writeHTTPError(w, err)
			return
		}
		transfers.set(req.ID, transfer{From: req.From, Amount: req.Amount, State: reserved})
		log.Printf("reserve %s from=%s amount=%d tracking_ref=%s", req.ID, req.From, req.Amount, req.TrackingRef)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /confirm", func(w http.ResponseWriter, r *http.Request) {
		var req confirmReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.ID == "" || req.From == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if refs.seen(req.TrackingRef) {
			log.Printf("confirm duplicate tracking_ref=%s transfer=%s", req.TrackingRef, req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		t, ok := transfers.get(req.ID)
		if !ok {
			writeHTTPError(w, errTransferNotFound)
			return
		}
		if t.State == confirmed || t.State == deposited {
			log.Printf("confirm already confirmed transfer=%s", req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State != reserved || t.From != req.From {
			writeHTTPError(w, errInvalidState)
			return
		}
		t.State = confirmed
		transfers.set(req.ID, t)
		log.Printf("confirm %s from=%s tracking_ref=%s", req.ID, req.From, req.TrackingRef)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /deposit", func(w http.ResponseWriter, r *http.Request) {
		var req depositReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.ID == "" || req.To == "" || req.Amount <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if refs.seen(req.TrackingRef) {
			log.Printf("deposit duplicate tracking_ref=%s transfer=%s", req.TrackingRef, req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		t, ok := transfers.get(req.ID)
		if !ok {
			writeHTTPError(w, errTransferNotFound)
			return
		}
		if t.State == deposited {
			log.Printf("deposit already deposited transfer=%s", req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State != confirmed || t.Amount != req.Amount {
			writeHTTPError(w, errInvalidState)
			return
		}
		if err := accounts.deposit(req.To, req.Amount); err != nil {
			writeHTTPError(w, err)
			return
		}
		t.To = req.To
		t.State = deposited
		transfers.set(req.ID, t)
		log.Printf("deposit %s to=%s amount=%d tracking_ref=%s", req.ID, req.To, req.Amount, req.TrackingRef)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /release", func(w http.ResponseWriter, r *http.Request) {
		var req transferReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.ID == "" || req.From == "" || req.Amount <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if refs.seen(req.TrackingRef) {
			log.Printf("release duplicate tracking_ref=%s transfer=%s", req.TrackingRef, req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		t, ok := transfers.get(req.ID)
		if !ok {
			log.Printf("release transfer not found %s (idempotent ok)", req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State == released || t.State == refunded {
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State != reserved {
			writeHTTPError(w, errInvalidState)
			return
		}
		if err := accounts.releaseHold(req.From, req.Amount); err != nil {
			writeHTTPError(w, err)
			return
		}
		t.State = released
		transfers.set(req.ID, t)
		log.Printf("release %s from=%s amount=%d tracking_ref=%s", req.ID, req.From, req.Amount, req.TrackingRef)
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /refund", func(w http.ResponseWriter, r *http.Request) {
		var req transferReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TrackingRef == "" || req.ID == "" || req.From == "" || req.Amount <= 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		time.Sleep(50 * time.Millisecond)
		if refs.seen(req.TrackingRef) {
			log.Printf("refund duplicate tracking_ref=%s transfer=%s", req.TrackingRef, req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		t, ok := transfers.get(req.ID)
		if !ok {
			log.Printf("refund transfer not found %s (idempotent ok)", req.ID)
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State == refunded || t.State == released {
			w.WriteHeader(http.StatusOK)
			return
		}
		if t.State != confirmed {
			writeHTTPError(w, errInvalidState)
			return
		}
		if err := accounts.releaseHold(req.From, req.Amount); err != nil {
			writeHTTPError(w, err)
			return
		}
		t.State = refunded
		transfers.set(req.ID, t)
		log.Printf("refund %s from=%s amount=%d tracking_ref=%s", req.ID, req.From, req.Amount, req.TrackingRef)
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("pay listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
