package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoTopic is returned when a send is attempted without an ntfy topic set. It
// is a caller/configuration problem (HTTP 400), distinct from an upstream ntfy
// failure (HTTP 502), so handlers can map it to the right status code.
var ErrNoTopic = errors.New("ntfy topic is not configured")

type Notifier struct {
	store *ConfigStore
	http  *http.Client
}

func NewNotifier(store *ConfigStore) *Notifier {
	return &Notifier{store: store, http: &http.Client{Timeout: 15 * time.Second}}
}

// Send publishes a message via ntfy using the saved configuration. Titles must
// stay ASCII (HTTP header). No tags are sent: ntfy renders them as emoji, and
// the title already says what happened.
func (n *Notifier) Send(title, message, priority string) error {
	cfg := n.store.Get()
	return n.send(cfg.NtfyServer, cfg.NtfyTopic, cfg.NtfyToken, title, message, priority)
}

// SendFor publishes an alert raised on the host with the given alias, to that
// host's own topic when it has one and to the global topic otherwise.
func (n *Notifier) SendFor(alias, title, message, priority string) error {
	cfg := n.store.Get()
	return n.send(cfg.NtfyServer, topicFor(cfg, alias), cfg.NtfyToken, title, message, priority)
}

// topicFor picks the ntfy topic for alerts from the host with this alias: its
// own override when set, the global topic otherwise. The daemon watchdock runs
// on ("local") has no host entry, so it always uses the global topic.
func topicFor(cfg Config, alias string) string {
	for _, h := range cfg.Hosts {
		if h.Alias != alias {
			continue
		}
		if t := strings.TrimSpace(h.NtfyTopic); t != "" {
			return t
		}
		break
	}
	return cfg.NtfyTopic
}

// SendTestTo sends the canned test message to an explicit target, letting the
// UI verify settings before they are saved.
func (n *Notifier) SendTestTo(server, topic, token string) error {
	return n.send(server, topic, token, "Test notification", "watchdock is connected and working", "default")
}

func (n *Notifier) send(server, topic, token, title, message, priority string) error {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return ErrNoTopic
	}
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = "https://ntfy.sh"
	}
	req, err := http.NewRequest(http.MethodPost, server+"/"+url.PathEscape(topic), strings.NewReader(message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", priority)
	if token = strings.TrimSpace(token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := n.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("ntfy: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}
