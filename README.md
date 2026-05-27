# temporal-money-transfer-demo

A small Go demo of why orchestrators belong in real systems — and what
Temporal gives you for free: durable retries, signals, timeouts, and
compensation. The workflow survives crashes, service outages, and human
delays without you writing a line of retry or rollback code.

## What the workflow does

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant API as cmd/api
    participant T as Temporal
    participant W as Worker<br/>(MoneyTransfer)
    participant Pay as cmd/pay
    participant SMS as cmd/sms

    User->>API: POST /transfers {amount: 5000}
    API->>T: ExecuteWorkflow(MoneyTransfer)
    API-->>User: 200 {transfer_id}

    T->>W: Reserve
    W->>Pay: POST /reserve
    Pay-->>W: 200
    Note over W,T: amount > $1000 → await ComplianceSignal<br/>(timer 2m → Escalate, then re-await)

    User->>API: POST /transfers/{id}/approve
    API->>T: SignalWorkflow(ComplianceSignal, Approved)
    T-->>W: signal delivered

    T->>W: Confirm
    W->>Pay: POST /confirm
    Pay-->>W: 200

    T->>W: SendSMS
    W->>SMS: POST /sms
    SMS-->>W: 200

    Note over W,T: Workflow complete
```

If `/reserve` or `/confirm` errors, Temporal retries with backoff
(unlimited, by default). On rejection or terminal failure after the
reservation succeeded, `Release` runs as saga compensation.

## Why an orchestrator

Without one, every step above becomes your problem: retry loops with
backoff, partial-failure rollback, durable state across process
restarts, human-in-the-loop waits measured in hours. Temporal makes
that the framework's job, and your workflow code stays a straight-line
description of intent.

## Run it

```bash
task up            # podman compose: temporal + ui + postgres + 4 svcs
task ns-create     # one-time: create the money_transfer namespace
task ui            # open Temporal UI at :8233
task demo-1        # $50, no compliance — happy path
task demo-2        # $5000, awaits compliance
task approve ID=tr-...
task status  ID=tr-...
```

## Break it, watch it heal

```bash
task pay-down                 # kill payment service mid-workflow
# Temporal UI shows the activity retrying with backoff.
# WorkflowID, signals, and earlier state remain intact.
task pay-up                   # activity succeeds on the next retry
```

Same trick with `sms-down` / `sms-up`. Reject a $5000 transfer
(`task reject ID=...`) to see compensation: `Release` runs, the
reservation rolls back, the workflow ends.

## Layout

```
internal/moneytransfer/   workflow.go, activity.go, transfer.go, decision.go
cmd/api/                  HTTP control plane
cmd/worker/               Temporal worker
cmd/pay/                  fake payment service
cmd/sms/                  fake SMS service
deploy/compose.yaml       podman compose stack
Taskfile.yaml             demo UX
```
