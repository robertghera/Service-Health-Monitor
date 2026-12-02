# Architecture note

Service Health Monitor - project 7. This note describes the design as it
stands and as it is planned; the last section says plainly what is not built.

## The shape

```
HTTP request
   │
   ▼
internal/api        routes, JSON decoding/encoding, error shape
   │
   ├──► internal/monitor    Target, validation, the state machine (N = 3)
   ├──► internal/store      targets, check history, incidents (in memory)
   └──► internal/check      one check of one target: TCP, HTTP, TLS expiry
                                   ▲
internal/scheduler ────────────────┘  one goroutine per target, on its interval
   │
   ▼
internal/alert      notifiers (log, webhook), called only on a state change
```

`cmd/app` builds these pieces and wires them together; nothing else knows how
the others are constructed.

A manual check (`POST /targets/{id}/check`) and a scheduled check go through
the same path: the checker produces an **observation** (up or down, response
time, reason), the state machine applies it to the target's **state**, and only
if the state changed is an incident opened or closed and an alert sent. The
observation is what one check saw; the state is what the service believes.

## The data

- **Targets:** name, type (`http` or `tcp`), address, interval, timeout, plus
  the current state and the count of consecutive disagreeing observations.
- **Check history:** one record per check (time, observed, response time).
  Uptime for a period is computed from the records inside that period.
- **Incidents:** start time, end time (empty while open), what was observed.

Everything is held in memory behind a mutex for now, so a restart loses it and
uptime starts again from nothing. Moving to SQLite, so that a restart does not
reset uptime, is planned once the in-memory version is complete.

## Three decisions

1. **Standard library router instead of a framework (chi, gin).** Go 1.22+
   `http.ServeMux` matches methods and path parameters (`POST /targets/{id}/check`),
   which is everything this service needs. Rejected chi: one less dependency,
   and nothing it adds is used here.
2. **The state machine is a pure function, not part of a handler or the
   scheduler.** It takes the current state and one observation and returns the
   new state and whether it changed. Rejected putting the logic in the handler:
   the manual check and the scheduler would each need a copy, and the rule that
   matters most in the project would be the hardest one to test.
3. **Initial state is `up`.** A new target is assumed up until 3 consecutive
   checks say otherwise. Rejected an `unknown` state: it would need its own
   rules for leaving it, and the project's own test expects `up` after two
   failures.

## What is not built yet

Built: the four common routes (`/health`, `/version`, `/`, `/reset`), the JSON
error helpers, and their tests. CI runs vet and tests before building the image.

Not built: targets and their validation, the TCP/HTTP/TLS checkers, the state
machine, manual checks, the scheduler, incidents, alerting, uptime, the status
page and persistence. `/reset` returns 204 but has no state to clear yet.
