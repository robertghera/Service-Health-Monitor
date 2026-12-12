# Architecture note

Service Health Monitor - project 7. This note describes the design as built;
the last section says what is not built and what was dropped.

## The shape

```
HTTP request
   │
   ▼
internal/api        routes, JSON in/out, error shape, the /status page
   │
   ├──► internal/store       targets, check history, incidents (SQLite file)
   │
   └──► internal/scheduler   Check: the one path every check goes through
           │                 Start: one goroutine per target, on its interval
           ├──► internal/check     one check: TCP connect, or HTTP GET plus
           │                       certificate expiry for https
           ├──► internal/store     RecordCheck: apply the result under one lock
           │      └─ internal/monitor   Target, validation, state machine (N = 3)
           └──► internal/alert     log always, webhook if ALERT_WEBHOOK_URL is set
```

`cmd/app` builds these pieces and wires them together; nothing else knows how
the others are constructed.

A manual check (`POST /targets/{id}/check`) and a scheduled tick both call
`scheduler.Check`. The checker produces an **observation** (up or down,
response time, reason). `store.RecordCheck` stores it in the history and
applies it to the target's **state**; if the state changed it opens or closes
an incident, under the same lock. Only then, and only on a change, is an alert
sent, on failure and on recovery. The observation is what one check saw; the
state is what the service believes.

## The data

- **Targets:** name, type (`http` or `tcp`), address, interval, timeout, the
  current state (starts `up`), the count of consecutive disagreeing
  observations, the last response time and, for https, the certificate expiry.
- **Check history:** one record per check (target, time, up or down). Uptime
  for a period is counted from the records inside that period, both ends
  included, never over all time.
- **Incidents:** target, start, end (empty while open), and what was observed.
  The times are when the monitor confirmed the change (the 3rd check), so the
  real outage began up to two intervals earlier.

Everything is saved in one SQLite file (`DB_PATH`, `/data/monitor.db` in the
image), behind one mutex. Targets and incidents are also kept in memory and
every change is written through; check history is only in the database, and
uptime is a `COUNT` over an index on (target, time). **A restart keeps
everything:** the targets are loaded and checked again, and uptime still counts
the checks made before the restart. Time while the monitor was stopped holds no
checks, so it counts neither for nor against a target. What a restart does lose
is a streak in progress: a target with 2 failures in a row needs 3 more.
`/reset` deletes every row and stops every scheduler goroutine.

## Three decisions

1. **Standard library router instead of a framework (chi, gin).** Go 1.22+
   `http.ServeMux` matches methods and path parameters (`POST /targets/{id}/check`),
   which is everything this service needs. Rejected chi: one less dependency,
   and nothing it adds is used here.
2. **The state machine lives in the domain, as `Target.Observe`, and counts
   consecutive observations.** It is called only from `store.RecordCheck`, so
   the manual route and the scheduler cannot apply the rule differently, and
   its counter is unexported, so no other package can change it. Rejected
   putting it in a handler (the scheduler would need a copy) and a sliding
   window ("3 of the last 5"), which lets a flapping service change state
   without ever failing 3 times in a row.
3. **SQLite, through the pure-Go driver `modernc.org/sqlite`.** A monitor
   that forgets its history on every deploy cannot report uptime honestly.
   SQLite is one file in the container, with no second service, so the image
   still runs alone on 8080. The pure-Go driver keeps `CGO_ENABLED=0` and the
   static binary. Rejected `mattn/go-sqlite3` (needs cgo), Postgres (a second
   container) and a JSON snapshot (rewrites the whole history on every check).
   A failed write is logged, not returned: checks and alerts go on.

## What is not built yet

Every route in the project description is built: targets, manual checks,
incidents, uptime over a period and `/status`, with TCP, HTTP and certificate
expiry checks, a per-target scheduler and alerts by log and webhook.

Not built, on purpose:

- **Deleting or editing a target.** Not in the project's routes.
- **Retrying a failed webhook.** A failed or full-queue webhook is logged as an
  error and dropped; queued webhooks are lost on exit. The log alert is always
  written.
- **Pruning the check history.** It grows by one record per check (about
  1440 a day per target at a 60 s interval); `/reset` is the only cleanup.
