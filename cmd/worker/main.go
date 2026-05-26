package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/martavoi/temporal-money-transfer-demo/internal/moneytransfer"
)

func main() {
	temporalHost := envOr("TEMPORAL_HOST", "temporal:7233")
	namespace := envOr("TEMPORAL_NAMESPACE", "default")
	payURL := envOr("PAY_URL", "http://pay:8081")
	smsURL := envOr("SMS_URL", "http://sms:8082")

	c, err := client.Dial(client.Options{HostPort: temporalHost, Namespace: namespace})
	if err != nil {
		log.Fatalf("dial temporal: %v", err)
	}
	defer c.Close()

	pay := &moneytransfer.PayActivities{URL: payURL, HTTP: &http.Client{Timeout: 3 * time.Second}}
	sms := &moneytransfer.SMSActivities{URL: smsURL, HTTP: &http.Client{Timeout: 3 * time.Second}}

	w := worker.New(c, moneytransfer.MoneyTransferQueue, worker.Options{})
	w.RegisterWorkflow(moneytransfer.MoneyTransfer)
	w.RegisterActivity(pay)
	w.RegisterActivity(sms)
	w.RegisterActivity(moneytransfer.Escalate)

	log.Printf("worker on %s queue=%s", temporalHost, moneytransfer.MoneyTransferQueue)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatalf("worker run: %v", err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
