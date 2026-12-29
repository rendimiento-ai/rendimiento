package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

func TestIntegrationCandidateChecksParents(t *testing.T) {
	const branch = "rendimiento-integracion/1-0123456789abcdef"
	const repo = "owner/repo"
	base, head, merge := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	for _, valid := range []bool{true, false} {
		t.Run(fmt.Sprintf("valid_parents_%t", valid), func(t *testing.T) {
			requests := make(chan string, 8)
			a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST /app/installations/42/access_tokens":
					_ = json.NewEncoder(w).Encode(map[string]string{"token": "test-token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
				case "POST /repos/owner/repo/git/refs":
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["ref"] != "refs/heads/"+branch || body["sha"] != base {
						t.Error("unexpected temporary ref")
					}
					requests <- "create"
					w.WriteHeader(http.StatusCreated)
				case "POST /repos/owner/repo/merges":
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["base"] != branch || body["head"] != head {
						t.Error("unexpected merge refs")
					}
					requests <- "merge"
					parent := base
					if !valid {
						parent = head
					}
					fmt.Fprintf(w, `{"sha":%q,"parents":[{"sha":%q},{"sha":%q}]}`, merge, parent, head)
				case "DELETE /repos/owner/repo/git/refs/heads/" + branch:
					requests <- "delete"
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request to %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			client := &Client{app: a, installation: 42}
			got, err := client.createIntegrationCandidate(context.Background(), repo, branch, base, head, "Test the integration candidate")
			if valid && (err != nil || got != merge) || !valid && (err == nil || got != "") {
				t.Fatalf("got candidate %q, error %v", got, err)
			}
			close(requests)
			var sequence []string
			for request := range requests {
				sequence = append(sequence, request)
			}
			want := "create merge"
			if !valid {
				want += " delete"
			}
			if strings.Join(sequence, " ") != want {
				t.Fatalf("requests = %v, want %s", sequence, want)
			}
		})
	}
}

// GitHub answers 204 when the base has the commit already: that is said, and
// the temporary branch goes.
func TestIntegrationCandidateAlreadyIn(t *testing.T) {
	const branch = "rendimiento-integracion/1-0123456789abcdef"
	deleted := false
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /app/installations/42/access_tokens":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "test-token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
		case "POST /repos/owner/repo/git/refs":
			w.WriteHeader(http.StatusCreated)
		case "POST /repos/owner/repo/merges":
			w.WriteHeader(http.StatusNoContent)
		case "DELETE /repos/owner/repo/git/refs/heads/" + branch:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request to %s %s", r.Method, r.URL.Path)
		}
	}))
	client := &Client{app: a, installation: 42}
	_, err := client.createIntegrationCandidate(context.Background(), "owner/repo", branch, strings.Repeat("a", 40), strings.Repeat("b", 40), "x")
	if !errors.Is(err, forja.ErrAlreadyIn) || !deleted {
		t.Fatalf("error %v, deleted %t", err, deleted)
	}
}

// The tree of a commit, which says whether two commits hold the same files
// (the integration queue, encargo 184).
func TestTreeSHA(t *testing.T) {
	sha, tree := strings.Repeat("a", 40), strings.Repeat("d", 40)
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /app/installations/42/access_tokens":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "test-token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
		case "GET /repos/owner/repo/git/commits/" + sha:
			fmt.Fprintf(w, `{"sha":%q,"tree":{"sha":%q}}`, sha, tree)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	c := &Client{app: a, installation: 42}
	if got, err := c.treeSHA(context.Background(), "owner/repo", sha); err != nil || got != tree {
		t.Fatalf("tree = %q, %v", got, err)
	}
	if got, err := c.treeSHA(context.Background(), "owner/repo", "main"); err == nil {
		t.Fatalf("took a name for a commit: %q", got)
	}
}

// A merge into a branch is made aside and the branch only moves forward to
// it: when it moved meanwhile, or both sides conflict, it stays as it was and
// nothing is left behind.
func TestMergeInto(t *testing.T) {
	head, main, merge, newer := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	for name, c := range map[string]struct {
		mergeStatus, moveStatus int
		want                    error
		sequence                string
	}{
		"clean":    {http.StatusCreated, http.StatusOK, nil, "create merge move delete"},
		"moved":    {http.StatusCreated, http.StatusUnprocessableEntity, forja.ErrMoved, "create merge move delete"},
		"conflict": {http.StatusConflict, http.StatusOK, forja.ErrConflict, "create merge delete"},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var sequence []string
			did := func(s string) { mu.Lock(); sequence = append(sequence, s); mu.Unlock() }
			a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				switch p := r.Method + " " + r.URL.Path; {
				case strings.HasSuffix(p, "/access_tokens"):
					_ = json.NewEncoder(w).Encode(map[string]string{"token": "test-token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
				case p == "POST /repos/owner/repo/git/refs":
					did("create")
					w.WriteHeader(http.StatusCreated)
				case p == "POST /repos/owner/repo/merges":
					did("merge")
					if body["commit_message"] != "Merge main into x" {
						t.Errorf("message = %v", body["commit_message"])
					}
					w.WriteHeader(c.mergeStatus)
					fmt.Fprintf(w, `{"sha":%q,"parents":[{"sha":%q},{"sha":%q}]}`, merge, head, main)
				case p == "PATCH /repos/owner/repo/git/refs/heads/x":
					did("move")
					if body["force"] != false || body["sha"] != merge {
						t.Errorf("the branch was moved with %v", body)
					}
					w.WriteHeader(c.moveStatus)
					fmt.Fprint(w, `{}`)
				case strings.HasPrefix(p, "DELETE /repos/owner/repo/git/refs/heads/rendimiento-integracion/0-"):
					did("delete")
					w.WriteHeader(http.StatusNoContent)
				case r.Method == http.MethodGet: // where the branch is now
					fmt.Fprintf(w, `{"sha":%q,"object":{"sha":%q},"commit":{"sha":%q}}`, newer, newer, newer)
				default:
					t.Errorf("unexpected request to %s", p)
				}
			}))
			got, err := (&Client{app: a, installation: 42}).mergeInto(context.Background(), "owner/repo", "x", head, main, "Merge main into x")
			if !errors.Is(err, c.want) || (c.want == nil) != (got == merge) {
				t.Errorf("got %q, %v; want %v", got, err, c.want)
			}
			mu.Lock()
			defer mu.Unlock()
			if s := strings.Join(sequence, " "); s != c.sequence {
				t.Errorf("did %q, want %q", s, c.sequence)
			}
		})
	}
}
