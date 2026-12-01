package choques

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"
)

// repo is a repository in memory: each commit with its parent and its
// files whole.
type repo struct {
	parent map[string]string
	files  map[string]map[string]string
	reads  int
	fail   bool
}

func newRepo() *repo {
	return &repo{parent: map[string]string{}, files: map[string]map[string]string{}}
}

// commit makes sha from parent with changes: a file to "" deletes it.
func (r *repo) commit(sha, parent string, changes map[string]string) {
	files := map[string]string{}
	for k, v := range r.files[parent] {
		files[k] = v
	}
	for k, v := range changes {
		if v == "" {
			delete(files, k)
		} else {
			files[k] = v
		}
	}
	r.parent[sha], r.files[sha] = parent, files
}

func (r *repo) MergeBase(_ context.Context, a, b string) (string, error) {
	if r.fail {
		return "", errors.New("the forja did not answer")
	}
	up := map[string]bool{}
	for c := a; c != ""; c = r.parent[c] {
		up[c] = true
	}
	for c := b; c != ""; c = r.parent[c] {
		if up[c] {
			return c, nil
		}
	}
	return "", nil
}

func (r *repo) ChangedFiles(_ context.Context, base, head string) ([]string, bool, error) {
	var out []string
	for k, v := range r.files[head] {
		if w, ok := r.files[base][k]; !ok || w != v {
			out = append(out, k)
		}
	}
	for k := range r.files[base] {
		if _, ok := r.files[head][k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, len(out) < 300, nil
}

func (r *repo) FileAt(_ context.Context, path, ref string) ([]byte, bool, error) {
	r.reads++
	v, ok := r.files[ref][path]
	return []byte(v), ok, nil
}

const alerts = "package alerts\n\nfunc a() {}\n\nfunc b() {}\n\nfunc c() {}\n"

func TestMerge(t *testing.T) {
	r := newRepo()
	r.commit("main0", "", map[string]string{"Alert.java": alerts, "README.md": "hola\n", "logo.png": "\x00png"})
	r.commit("a", "main0", map[string]string{"Alert.java": "package alerts\n\nfunc a() { uno() }\n\nfunc b() {}\n\nfunc c() {}\n"})
	r.commit("b", "main0", map[string]string{"Alert.java": "package alerts\n\nfunc a() { dos() }\n\nfunc b() {}\n\nfunc c() {}\n"})
	r.commit("c", "main0", map[string]string{"Alert.java": "package alerts\n\nfunc a() {}\n\nfunc b() {}\n\nfunc c() { tres() }\n", "nuevo.go": "x\n"})
	r.commit("d", "main0", map[string]string{"README.md": ""})
	r.commit("e", "main0", map[string]string{"README.md": "adiós\n"})
	r.commit("f", "main0", map[string]string{"logo.png": "\x00png2"})
	r.commit("g", "main0", map[string]string{"logo.png": "\x00png3"})
	r.commit("h", "main0", map[string]string{"nuevo.go": "x\n"})
	r.commit("a2", "a", map[string]string{"otro.go": "y\n"})
	r.commit("solo", "", map[string]string{"x": "y"})

	cases := []struct {
		name, a, b string
		want       Result
	}{
		{"the same line", "a", "b", Result{Base: "main0", Files: []string{"Alert.java"}}},
		{"different places of one file", "a", "c", Result{Base: "main0", Files: []string{}}},
		{"deleted on one side, changed on the other", "d", "e", Result{Base: "main0", Files: []string{"README.md"}}},
		{"a binary file changed differently", "f", "g", Result{Base: "main0", Files: []string{"logo.png"}}},
		{"the same file added the same way", "c", "h", Result{Base: "main0", Files: []string{}}},
		{"one holds the other", "a", "a2", Result{Base: "a"}},
		{"histories that never meet", "a", "solo", Result{Why: WhyUnrelated}},
	}
	for _, c := range cases {
		got, err := Merge(context.Background(), r, c.a, c.b)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v, want %+v", c.name, got, err, c.want)
		}
		back, _ := Merge(context.Background(), r, c.b, c.a)
		if !reflect.DeepEqual(back.Files, c.want.Files) || back.Why != c.want.Why {
			t.Errorf("%s, the other way round: %+v", c.name, back)
		}
	}

	r.fail = true
	if _, err := Merge(context.Background(), r, "a", "b"); err == nil {
		t.Error("the forja's error was taken for an answer")
	}
}

// Too many files on both sides: not worked out, and the files are not read.
func TestMergeTooMany(t *testing.T) {
	r := newRepo()
	r.commit("m", "", nil)
	ca, cb := map[string]string{}, map[string]string{}
	for i := 0; i <= MaxShared; i++ {
		f := string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".txt"
		ca[f], cb[f] = "uno\n", "dos\n"
	}
	r.commit("a", "m", ca)
	r.commit("b", "m", cb)
	got, err := Merge(context.Background(), r, "a", "b")
	if err != nil || got.Why != WhyTooMany || r.reads != 0 {
		t.Fatalf("%+v %v, %d reads", got, err, r.reads)
	}
}

// known answers Build from a list of results by pair.
func known(results map[[2]string]Result) func(a, b string) (Result, bool) {
	return func(a, b string) (Result, bool) {
		x, y := Key(a, b)
		res, ok := results[[2]string{x, y}]
		return res, ok
	}
}

func pair(a, b string) [2]string {
	x, y := Key(a, b)
	return [2]string{x, y}
}

func TestBuild(t *testing.T) {
	clean := Result{Base: "base", Files: []string{}}
	ramas := []Rama{
		{Encargo: 85, Branch: "feature/encargo-85", SHA: "s85"},
		{Encargo: 86, Branch: "feature/encargo-86", SHA: "s86"},
		{Encargo: 90, Branch: "feature/encargo-90", SHA: "s90"},
		{Encargo: 83, Branch: "feature/encargo-83", SHA: "s83"},
		{Encargo: 70, Branch: "feature/encargo-70", SHA: "s70"}, // already merged some other way
	}
	results := map[[2]string]Result{
		pair("main", "s85"): clean,
		pair("main", "s86"): clean,
		pair("main", "s90"): clean,
		pair("main", "s83"): {Base: "base", Files: []string{"go.sum"}},
		pair("main", "s70"): {Base: "s70"},
		pair("s85", "s86"):  clean,
		pair("s85", "s90"):  clean,
		pair("s85", "s83"):  clean,
		pair("s86", "s90"):  {Base: "base", Files: []string{"AlertService.java"}},
		pair("s86", "s83"):  clean,
		pair("s90", "s83"):  {Base: "base", Files: []string{"AlertService.java", "README.md"}},
	}
	m := Build(Input{MainSHA: "main", Ramas: ramas, Known: known(results)})
	if !m.Complete {
		t.Error("not complete")
	}
	if got, want := m.Order(), []int64{85, 86, 90, 83}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	e85, _ := m.Of(85)
	if !e85.Clean || e85.Turn != 1 || e85.Of != 4 {
		t.Errorf("85: %+v", e85)
	}
	e90, _ := m.Of(90)
	want90 := []Choque{
		{Encargo: 83, Branch: "feature/encargo-83", Files: []string{"AlertService.java", "README.md"}},
		{Encargo: 86, Branch: "feature/encargo-86", Files: []string{"AlertService.java"}},
	}
	if e90.Clean || len(e90.Main) != 0 || !reflect.DeepEqual(e90.Con, want90) || e90.Turn != 3 {
		t.Errorf("90: %+v", e90)
	}
	e83, _ := m.Of(83)
	if !reflect.DeepEqual(e83.Main, []string{"go.sum"}) || e83.Turn != 4 || e83.Clean {
		t.Errorf("83 conflicts with the default branch, so it goes last: %+v", e83)
	}
	if _, ok := m.Of(70); ok {
		t.Error("a branch the default branch already holds is on the map")
	}
}

// What is not worked out yet says so, and what cannot be, why; neither is
// called clean.
func TestBuildNotKnown(t *testing.T) {
	ramas := []Rama{{Encargo: 1, Branch: "uno", SHA: "s1"}, {Encargo: 2, Branch: "dos", SHA: "s2"}}
	results := map[[2]string]Result{
		pair("main", "s1"): {Base: "b", Files: []string{}},
		pair("s1", "s2"):   {Base: "b", Why: WhyTooMany},
	}
	m := Build(Input{MainSHA: "main", Ramas: ramas, Known: known(results)})
	if m.Complete {
		t.Error("complete, with the merge of 2 and the default branch not known")
	}
	e1, _ := m.Of(1)
	if e1.Clean || !reflect.DeepEqual(e1.Sin, []Sin{{Encargo: 2, Why: WhyTooMany}}) || e1.Turn != 1 {
		t.Errorf("1: %+v", e1)
	}
	e2, _ := m.Of(2)
	if e2.Clean || !reflect.DeepEqual(e2.Sin, []Sin{{}, {Encargo: 1, Why: WhyTooMany}}) || e2.Turn != 2 {
		t.Errorf("2: %+v", e2)
	}
}

// The case encargo 109 asks for: two branches that change the same line
// name each other and the file; one that changes nothing they do goes in
// clean; once one of the two is merged, the other conflicts with the
// default branch.
func TestTwoBranchesOneLine(t *testing.T) {
	r := newRepo()
	r.commit("main0", "", map[string]string{"AlertService.java": alerts, "README.md": "hola\n"})
	r.commit("s1", "main0", map[string]string{"AlertService.java": "package alerts\n\nfunc a() { uno() }\n\nfunc b() {}\n\nfunc c() {}\n"})
	r.commit("s2", "main0", map[string]string{"AlertService.java": "package alerts\n\nfunc a() { dos() }\n\nfunc b() {}\n\nfunc c() {}\n"})
	r.commit("s3", "main0", map[string]string{"README.md": "hola, mundo\n"})
	ramas := []Rama{{Encargo: 1, Branch: "uno", SHA: "s1"}, {Encargo: 2, Branch: "dos", SHA: "s2"}, {Encargo: 3, Branch: "tres", SHA: "s3"}}

	build := func(main string, ramas []Rama) Mapa {
		results := map[[2]string]Result{}
		shas := []string{main}
		for _, x := range ramas {
			shas = append(shas, x.SHA)
		}
		for i := range shas {
			for j := i + 1; j < len(shas); j++ {
				res, err := Merge(context.Background(), r, shas[i], shas[j])
				if err != nil {
					t.Fatal(err)
				}
				results[pair(shas[i], shas[j])] = res
			}
		}
		return Build(Input{MainSHA: main, Ramas: ramas, Known: known(results)})
	}

	m := build("main0", ramas)
	e1, _ := m.Of(1)
	e2, _ := m.Of(2)
	e3, _ := m.Of(3)
	if len(e1.Con) != 1 || e1.Con[0].Encargo != 2 || !reflect.DeepEqual(e1.Con[0].Files, []string{"AlertService.java"}) {
		t.Errorf("1 does not name 2 and the file: %+v", e1)
	}
	if len(e2.Con) != 1 || e2.Con[0].Encargo != 1 || !reflect.DeepEqual(e2.Con[0].Files, []string{"AlertService.java"}) {
		t.Errorf("2 does not name 1 and the file: %+v", e2)
	}
	if !e3.Clean || e3.Turn != 1 {
		t.Errorf("3 does not go in clean, first: %+v", e3)
	}
	// Of the two, the first goes in as it is, and the second after it.
	if len(e1.Despues) != 0 || !reflect.DeepEqual(e2.Despues, []int64{1}) || e1.Turn != 2 {
		t.Errorf("after: 1 %+v, 2 %+v", e1, e2)
	}

	// 1 is merged as a squash: the default branch gets its change in a
	// commit of its own. 1 still shows until its encargo is reviewed, with
	// nothing left to conflict.
	r.commit("main1", "main0", map[string]string{"AlertService.java": r.files["s1"]["AlertService.java"]})
	m = build("main1", ramas)
	if e1, _ = m.Of(1); len(e1.Main) != 0 {
		t.Errorf("1 after its squash: %+v", e1)
	}
	e2, _ = m.Of(2)
	if !reflect.DeepEqual(e2.Main, []string{"AlertService.java"}) {
		t.Errorf("2 does not conflict with the default branch after 1 is merged: %+v", e2)
	}
	if e2.Turn != m.Encargos[len(m.Encargos)-1].Turn {
		t.Errorf("2, which has to be updated, is not last: %v", m.Order())
	}

	// The default branch holds s1 itself (a merge commit, or a fast
	// forward): it leaves the map.
	r.commit("main2", "s1", map[string]string{})
	m = build("main2", ramas)
	if _, ok := m.Of(1); ok {
		t.Errorf("1 is still on the map once the default branch holds it: %v", m.Order())
	}
	e2, _ = m.Of(2)
	if !reflect.DeepEqual(e2.Main, []string{"AlertService.java"}) {
		t.Errorf("2 after the merge commit: %+v", e2)
	}
}

// Once an encargo is merged, the ready ones that conflicted with it in the
// files where they now conflict with the default branch say so, and the
// map names it; one that conflicted elsewhere does not. Probado is the
// latest try against the default branch.
func TestBuildAvances(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	known := known(map[[2]string]Result{
		pair("m", "a"): {Base: "o", Files: []string{"x.go"}, At: t0},
		pair("m", "b"): {Base: "o", Files: []string{"y.go"}, At: t0.Add(time.Minute)},
		pair("m", "c"): {Base: "o", At: t0.Add(-time.Hour)},
		pair("a", "b"): {Base: "o"},
		pair("a", "c"): {Base: "o"},
		pair("b", "c"): {Base: "o"},
		pair("a", "z"): {Base: "o", At: t0.Add(2 * time.Hour)}, // not with the default branch: not a try of it
	})
	m := Build(Input{MainSHA: "m", Known: known,
		Ramas: []Rama{{Encargo: 4, SHA: "a"}, {Encargo: 5, SHA: "b"}, {Encargo: 6, SHA: "c"}},
		Previos: []Previo{
			{SHA: "a", Encargo: 2, Files: []string{"w.go", "x.go"}},
			{SHA: "a", Encargo: 1, Files: []string{"x.go"}},
			{SHA: "b", Encargo: 2, Files: []string{"z.go"}}, // elsewhere
			{SHA: "c", Encargo: 2, Files: []string{"x.go"}}, // goes in clean
		}})
	if e, _ := m.Of(4); !reflect.DeepEqual(e.Desde, []int64{1, 2}) {
		t.Errorf("4 since %v", e.Desde)
	}
	for _, n := range []int64{5, 6} {
		if e, _ := m.Of(n); len(e.Desde) != 0 {
			t.Errorf("%d since %v", n, e.Desde)
		}
	}
	if want := []Avance{{Encargo: 2, Ramas: []int64{4}}, {Encargo: 1, Ramas: []int64{4}}}; !reflect.DeepEqual(m.Avances, want) {
		t.Errorf("avances %+v, want %+v", m.Avances, want)
	}
	if m.Probado == nil || !m.Probado.Equal(t0.Add(time.Minute)) {
		t.Errorf("probado %v", m.Probado)
	}
}
