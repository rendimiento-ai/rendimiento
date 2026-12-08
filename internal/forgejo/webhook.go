package forgejo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// ParseWebhook checks a delivery's signature (X-Forgejo-Signature, or
// Gitea's X-Gitea-Signature: the body's HMAC-SHA256 in hex) against each
// connection's webhook secret, and reads the events rendimiento acts on: a
// push to a branch, a branch deleted, and a pull request opened, reopened
// or closed (merged or not). Any other event comes back with only its Kind.
func (f *Forja) ParseWebhook(header http.Header, body []byte) (*forja.Event, error) {
	sig := header.Get("X-Forgejo-Signature")
	if sig == "" {
		sig = header.Get("X-Gitea-Signature")
	}
	c, err := f.deliveredBy(context.Background(), sig, body)
	if err != nil {
		return nil, err
	}
	kind := header.Get("X-Forgejo-Event")
	if kind == "" {
		kind = header.Get("X-Gitea-Event")
	}
	return parseWebhook(c, kind, body)
}

// deliveredBy is the connection whose webhook secret signed a delivery.
func (f *Forja) deliveredBy(ctx context.Context, sig string, body []byte) (*Connection, error) {
	if f == nil || f.Connections == nil {
		return nil, ErrNotConnected
	}
	list, err := f.Connections.ForgejoConnections(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotConnected
	}
	got, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(sig), "sha256="))
	if err != nil || len(got) == 0 {
		return nil, forja.ErrBadSignature
	}
	var found *Connection
	for _, c := range list {
		sec, err := f.secret(ctx, c.ID, false)
		if err != nil || sec.WebhookSecret == "" {
			continue
		}
		// Every connection is compared, so the time taken says nothing of
		// which one matched.
		if hmac.Equal(got, mac(sec.WebhookSecret, body)) && found == nil {
			found = c
		}
	}
	if found == nil {
		return nil, forja.ErrBadSignature
	}
	return found, nil
}

// Sign is a delivery's signature with secret, in hex: what Forgejo sends.
func Sign(secret string, body []byte) string { return hex.EncodeToString(mac(secret, body)) }

// mac is the body's HMAC-SHA256 with secret.
func mac(secret string, body []byte) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return m.Sum(nil)
}

// parseWebhook reads a delivery of connection c, already checked.
func parseWebhook(c *Connection, kind string, body []byte) (*forja.Event, error) {
	var payload struct {
		Ref     string `json:"ref"`
		RefType string `json:"ref_type"` // a delete event's: branch or tag
		After   string `json:"after"`
		Commits []struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"commits"`
		HeadCommit *struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"head_commit"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Action string `json:"action"`
		Number int    `json:"number"`
		Pull   *struct {
			Number   int        `json:"number"`
			Merged   bool       `json:"merged"`
			MergedAt *time.Time `json:"merged_at"`
			Head     struct {
				Ref  string `json:"ref"`
				SHA  string `json:"sha"`
				Repo *struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
			Base struct {
				Repo *struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"base"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, forja.ErrBadPayload
	}
	ev := &forja.Event{Kind: kind}
	repo := payload.Repository.FullName
	switch kind {
	case "push":
		branch, ok := strings.CutPrefix(payload.Ref, "refs/heads/")
		if !ok || repo == "" {
			break
		}
		p := &forja.Push{Installation: c.ID, Repo: RepoOf(c, repo), Branch: branch, SHA: payload.After,
			Deleted: payload.After != "" && strings.Trim(payload.After, "0") == ""}
		for _, cm := range payload.Commits {
			p.Messages = append(p.Messages, cm.Message)
			if cm.ID == payload.After {
				p.SkipCI = forja.SaysSkipCI(cm.Message)
			}
		}
		if hc := payload.HeadCommit; hc != nil && hc.ID == payload.After && len(payload.Commits) == 0 {
			p.SkipCI = forja.SaysSkipCI(hc.Message)
		}
		ev.Push = p
	case "delete":
		// Forgejo tells a branch deleted with an event of its own, its ref
		// the bare branch name.
		if payload.RefType != "branch" || repo == "" || payload.Ref == "" {
			break
		}
		branch := strings.TrimPrefix(payload.Ref, "refs/heads/")
		ev.Push = &forja.Push{Installation: c.ID, Repo: RepoOf(c, repo), Branch: branch, Deleted: true}
	case "pull_request":
		pr := payload.Pull
		if pr == nil {
			break
		}
		number := pr.Number
		if number == 0 {
			number = payload.Number
		}
		if number == 0 {
			break
		}
		target := repo
		if pr.Base.Repo != nil && pr.Base.Repo.FullName != "" {
			target = pr.Base.Repo.FullName
		}
		ch := &forja.ChangeEvent{Repo: RepoOf(c, target), Number: number, HeadRef: pr.Head.Ref, HeadSHA: pr.Head.SHA}
		if pr.Head.Repo != nil && pr.Head.Repo.FullName != "" {
			ch.HeadRepo = RepoOf(c, pr.Head.Repo.FullName)
		}
		switch payload.Action {
		case "opened", "reopened":
			ch.Action = payload.Action
		case "closed":
			ch.Action = "closed"
			if pr.Merged {
				ch.Merged, ch.MergedAt = true, pr.MergedAt
			}
		default:
			ch.Action = payload.Action // synchronized, edited...: ignored
		}
		ev.Change = ch
	}
	return ev, nil
}
