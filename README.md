# temporal-money-transfer-demo

A small Go demo of why orchestrators belong in real systems — and what
Temporal gives you for free: durable retries, signals, timeouts, and
compensation. The workflow survives crashes, service outages, and human
delays without you writing a line of retry or rollback code.

## What the workflow does

A transfer is two ledger legs: **debit the sender** (`from`), then **credit
the recipient** (`to`). Reserve holds funds on the sender account;
Confirm captures them; Deposit delivers to the recipient.

After reserve, every transfer enters a **5-minute hold window**. During
hold, compliance review (for amounts over $1000) runs in parallel with the
timer. The customer can cancel within that window. Once hold elapses and
compliance is approved (if required), the workflow confirms and completes.

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant API as cmd/api
    participant T as Temporal
    participant W as Worker<br/>(MoneyTransfer)
    participant Pay as cmd/pay
    participant SMS as cmd/sms

    User->>API: POST /transfers {from, to, amount}
    API->>T: ExecuteWorkflow(MoneyTransfer)
    API-->>User: 200 {transfer_id}

    T->>W: Reserve
    W->>Pay: POST /reserve {from, amount}
    Pay-->>W: 200
    Note over W,T: HoldWindow 5m — compliance + cancel in parallel

    alt Customer cancels during hold
        User->>API: POST /transfers/{id}/cancel
        API->>T: SignalWorkflow(cancel-request)
        W->>Pay: Release
    else Compliance rejects during hold
        User->>API: POST /transfers/{id}/reject
        W->>Pay: Release
    else Hold elapsed and compliance OK
        User->>API: POST /transfers/{id}/approve
        T->>W: Confirm → Deposit → SendSMS
    end
```

Every expected business outcome — `Completed`, `Cancelled`, `Rejected`,
`InsufficientFunds`, `InvalidTransfer` — is a successful workflow completion
(`status=COMPLETED`) carrying a typed `outcome` field on the API response.
Workflow `status=FAILED` is reserved for genuinely unexpected conditions
(unclassified activity errors after retry exhaustion, post-deposit SMS
failure where compensation is not possible). This keeps `FAILED` meaningful
as an alerting signal — user-initiated cancels and policy rejections do not
muddy that channel.

If pay activities error, Temporal retries transient failures with backoff.
Deterministic pay errors (insufficient funds, invalid state) fail fast via
`NonRetryableApplicationError`, which the workflow then maps to a
business `outcome` on a COMPLETED execution. On terminal failure after
reserve, compensation depends on how far the transfer got:

| Failure point | Compensation |
|---------------|--------------|
| Insufficient funds (pre-reserve) | None |
| Cancel / compliance reject during hold | `Release` — return hold on sender |
| After confirm, before deposit | `Refund` — reverse capture on sender |
| After deposit | None (funds already with recipient; SMS failure is out of scope) |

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
task demo-1        # $50, no compliance — happy path (5m hold)
task balances      # show acct-1 / acct-2 balances after a transfer
task demo-2        # $5000, awaits compliance during hold
task approve ID=tr-...
task cancel ID=tr-...   # cancel during hold window
task status  ID=tr-...  # includes phase + reason on failure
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
reservation rolls back, `reason=ComplianceRejected`. Use `task demo-3`
to cancel a transfer during hold and verify balances restore.

## Layout

```
internal/moneytransfer/   workflow.go, transfer.go, decision.go
internal/moneytransfer/activities/  pay + sms activities
cmd/api/                  HTTP control plane
cmd/worker/               Temporal worker
cmd/pay/                  fake payment service (ledger + reserve/confirm/deposit)
cmd/sms/                  fake SMS service
deploy/compose.yaml       podman compose stack
Taskfile.yaml             demo UX
```
