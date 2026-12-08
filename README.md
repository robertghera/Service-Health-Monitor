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

**Current state:** only the common routes from the ATAD template exist so far
(`/health`, `/version`, `/`, `/reset`). The monitoring routes are being built;
see `docs/architecture.md` for what is done and what is not.

## How to run it

```
docker run --rm -p 8080:8080 ghcr.io/robertghera/service-health-monitor:latest
```

Alerts always go to the log. To also POST them as JSON to a webhook (a Slack
or Mattermost incoming webhook works as is), set `ALERT_WEBHOOK_URL`:

```
docker run --rm -p 8080:8080 -e ALERT_WEBHOOK_URL=https://example.com/hook ghcr.io/robertghera/service-health-monitor:latest
```

To build and run without Docker (Go 1.27):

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
