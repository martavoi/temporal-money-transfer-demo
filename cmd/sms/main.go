package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

type smsReq struct {
	To      string `json:"to"`
	Message string `json:"message"`
}

func main() {
	addr := os.Getenv("SMS_ADDR")
	if addr == "" {
		addr = ":8082"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /sms", func(w http.ResponseWriter, r *http.Request) {
		var req smsReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.To == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		log.Printf("SMS to %s: %s", req.To, req.Message)
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("sms listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
