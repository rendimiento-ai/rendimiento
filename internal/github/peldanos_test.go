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
