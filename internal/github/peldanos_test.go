package github

import "testing"

func TestAprobada(t *testing.T) {
	r := func(user, state, commit string) resena {
		x := resena{State: state, CommitID: commit}
		x.User.Login = user
		return x
	}
	cases := []struct {
		name string
		rs   []resena
		want bool
	}{
		{"sin reseñas", nil, false},
		{"aprobada en la punta", []resena{r("ana", "APPROVED", "abc")}, true},
		{"aprobada en un commit anterior", []resena{r("ana", "APPROVED", "old")}, false},
		{"un comentario no quita la aprobación", []resena{r("ana", "APPROVED", "abc"), r("ana", "COMMENTED", "abc")}, true},
		{"otro pide cambios", []resena{r("ana", "APPROVED", "abc"), r("beto", "CHANGES_REQUESTED", "abc")}, false},
		{"pidió cambios y luego aprobó", []resena{r("beto", "CHANGES_REQUESTED", "abc"), r("beto", "APPROVED", "abc")}, true},
		{"aprobación descartada", []resena{r("ana", "APPROVED", "abc"), r("ana", "DISMISSED", "abc")}, false},
	}
	for _, c := range cases {
		if got := aprobada(c.rs, "abc"); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A comment on a pull request is a command (encargo 173); one on an issue,
// or an edit, is not.
func TestParseIssueComment(t *testing.T) {
	body := func(action, pr string) []byte {
		return []byte(`{"action":"` + action + `","installation":{"id":7},"repository":{"full_name":"acme/web"},
			"issue":{"number":12` + pr + `},
			"comment":{"id":99,"body":"/rendimiento corre web:e2e","user":{"login":"ana","type":"User"},"author_association":"MEMBER"}}`)
	}
	ev, err := parseWebhook("issue_comment", body("created", `,"pull_request":{"url":"https://example.com/pulls/12"}`))
	if err != nil {
		t.Fatal(err)
	}
	c := ev.Comentario
	if c == nil || c.Repo != "acme/web" || c.Number != 12 || c.ID != 99 || c.Author != "ana" || c.Bot || c.Association != "MEMBER" || c.Installation != 7 || c.Body != "/rendimiento corre web:e2e" {
		t.Fatalf("comment: %+v", c)
	}
	for name, b := range map[string][]byte{
		"on an issue": body("created", ""),
		"edited":      body("edited", `,"pull_request":{"url":"https://example.com/pulls/12"}`),
	} {
		ev, err := parseWebhook("issue_comment", b)
		if err != nil || ev.Comentario != nil {
			t.Errorf("%s: %+v %v", name, ev, err)
		}
	}
}
