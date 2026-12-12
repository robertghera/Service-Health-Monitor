# Service Health Monitor

A web service that checks whether other services are alive and responsive,
alerts when they are not, and publishes a status page. It is meant for anyone
who runs a few services and wants to know when one of them stops working,
without being woken up by a single dropped packet.

- **Student:** Gherasim-Piroska Robert, group SE
- **Project:** 7 - Service Health Monitor
- **Language:** Go

## What it does

The monitor keeps a list of targets (an HTTP URL or a TCP address) and checks
each one at its own interval, with its own timeout. A single check produces an
*observation* (up or down, plus a response time). The service keeps a separate
*state* for each target, and the state changes only after 3 consecutive
observations disagree with it. One failed check is not an outage.

When a target's state changes, the monitor records an incident and sends an
alert, on failure and on recovery. It computes uptime over a stated period and
publishes a status page written for people who are not operators.

An `https` target is also judged by its certificate: one that expires within
7 days counts as a failed check. Everything is saved in a SQLite file, so a
restart keeps the targets, history and incidents; `docs/architecture.md`
describes the design.

## Routes

| Route | Method | What it does |
|---|---|---|
| `/health` | GET | `{"status":"ok","uptime_seconds":...}` |
| `/version` | GET | app, version, commit and build time |
| `/` | GET | HTML page naming the app, student and project |
| `/reset` | POST | 204, discards every target, check and incident |
| `/targets` | POST | add a target, returns 201 |
| `/targets` | GET | targets with state, last response time and uptime (last 24 h) |
| `/targets/{id}/check` | POST | one check now: `observed`, `response_ms`, `state` |
| `/targets/{id}/uptime` | GET | `?from=&to=` (`YYYY-MM-DD` or ISO 8601), defaults to the last 24 h |
| `/incidents` | GET | incidents, newest first |
| `/status` | GET | HTML status page for people who are not operators |

## How to run it

```
docker run --rm -p 8080:8080 ghcr.io/robertghera/service-health-monitor:latest
```

Data is saved to `/data/monitor.db` inside the container (set `DB_PATH` to
change it). Mount a volume there to keep it when the container is replaced:

```
docker run --rm -p 8080:8080 -v shm-data:/data ghcr.io/robertghera/service-health-monitor:latest
```

Alerts always go to the log. To also POST them as JSON to a webhook (a Slack
or Mattermost incoming webhook works as is), set `ALERT_WEBHOOK_URL`:

```
docker run --rm -p 8080:8080 -e ALERT_WEBHOOK_URL=https://example.com/hook ghcr.io/robertghera/service-health-monitor:latest
```

To build and run without Docker (Go 1.27); the database is `monitor.db` in
the current folder:

```
go run ./cmd/app
go run ./cmd/app --version
```

Run the tests:

```
go test ./...
```

## What you should see

```
curl.exe -i http://localhost:8080/health
```

```
HTTP/1.1 200 OK
Content-Type: application/json

{"status":"ok","uptime_seconds":3}
```

The project's own test: a target that cannot answer, checked twice.

```
curl.exe -i -H "Content-Type: application/json" -d '{"name":"ghost","type":"tcp","address":"127.0.0.1:9","interval_seconds":60,"timeout_seconds":2}' http://localhost:8080/targets
curl.exe -i -X POST http://localhost:8080/targets/1/check
curl.exe -i -X POST http://localhost:8080/targets/1/check
curl.exe -i http://localhost:8080/targets
curl.exe -i http://localhost:8080/incidents
```

Both checks answer `"observed":"down"` but `"state":"up"`, and `/incidents` is
`[]`: two failures out of the three needed are not an outage. A third check
turns the state `down`, opens an incident and logs an `ALERT` line. Open
<http://localhost:8080/status> to see the same thing written for a
non-operator.
