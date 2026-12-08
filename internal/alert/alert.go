// Package alert tells people when a target's state changes: always in the
// log, and by webhook when one is configured.
package alert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"atad-project/internal/monitor"
)

type Alert struct {
	TargetID   int           `json:"target_id"`
	TargetName string        `json:"target_name"`
	Address    string        `json:"address"`
	State      monitor.State `json:"state"` // the new state
	At         time.Time     `json:"at"`
	Reason     string        `json:"reason"`
	Text       string        `json:"text"` // chat webhooks (Slack, Mattermost) show only this
}

// StateChange builds the alert for t, which has just changed to t.State.
// lastReason is why the last check failed; unused on recovery.
func StateChange(t monitor.Target, lastReason string, at time.Time) Alert {
	a := Alert{TargetID: t.ID, TargetName: t.Name, Address: t.Address, State: t.State, At: at}
	if t.State == monitor.StateDown {
		a.Reason = monitor.DownReason(lastReason)
		a.Text = fmt.Sprintf("DOWN: %s (%s). %s.", t.Name, t.Address, strings.TrimSuffix(a.Reason, "."))
	} else {
		a.Reason = fmt.Sprintf("%d checks in a row succeeded", monitor.N)
		a.Text = fmt.Sprintf("RECOVERED: %s (%s) is up again. %s.", t.Name, t.Address, a.Reason)
	}
	return a
}

type Notifier struct {
	log     *slog.Logger
	webhook string
	client  *http.Client
	queue   chan Alert
}

// New starts the webhook sender; webhookURL "" means log only.
func New(log *slog.Logger, webhookURL string) *Notifier {
	n := &Notifier{
		log:     log,
		webhook: webhookURL,
		client:  &http.Client{Timeout: 5 * time.Second},
		queue:   make(chan Alert, 100),
	}
	if webhookURL != "" {
		go n.deliver()
	}
	return n
}

// Send logs a at once and queues the webhook, so a slow receiver never delays
// a check. Webhooks go out one at a time, in the order sent.
func (n *Notifier) Send(a Alert) {
	n.log.Warn("ALERT "+a.Text, "target_id", a.TargetID, "state", a.State)
	if n.webhook == "" {
		return
	}
	select {
	case n.queue <- a:
	default:
		n.log.Error("alert queue full, webhook not sent", "target_id", a.TargetID, "state", a.State)
	}
}

func (n *Notifier) deliver() {
	for a := range n.queue {
		if err := n.post(a); err != nil {
			n.log.Error("alert webhook failed", "target_id", a.TargetID, "state", a.State, "err", err)
		}
	}
}

func (n *Notifier) post(a Alert) error {
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	resp, err := n.client.Post(n.webhook, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook answered HTTP %d", resp.StatusCode)
	}
	return nil
}
