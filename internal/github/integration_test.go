package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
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
			got, err := client.createIntegrationCandidate(context.Background(), repo, branch, base, head)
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
