package agentes

// Encargos about the infrastructure: of no app, done in the repository the
// organization keeps its cluster's configuration in (store.InfraRepo),
// which an administrator chose. rendimiento builds nothing there, so there
// is no run to wait for: the coding agent checks what it can by itself,
// commits to its own branch and hands it over saying nobody tested it. It
// only changes files: it never sees the cluster nor applies anything, and
// a person merges and applies.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// InfraStore is where the infrastructure's repository is kept (store.Store).
type InfraStore interface {
	InfraRepoOf(ctx context.Context, orgID int64) (store.InfraRepo, error)
}

// repoDe is what an encargo is done in: its app or, for one about the
// infrastructure, the organization's repository of it.
func (c *Coder) repoDe(ctx context.Context, e store.Encargo) (*store.App, error) {
	if e.Infra {
		if st, ok := c.Store.(InfraStore); ok {
			r, err := st.InfraRepoOf(ctx, e.OrgID)
			if err == nil {
				return r.App(), nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
		}
		return nil, errors.New(c.say("la infraestructura no tiene repositorio: un administrador lo escoge en la página de IA", "the infrastructure has no repository: an administrator chooses it on the AI page"))
	}
	app, err := c.Store.GetApp(ctx, e.App)
	if err != nil || app.OrgID != e.OrgID {
		return nil, fmt.Errorf("no app %q", e.App)
	}
	return app, nil
}

// commitTool takes commit_and_test's place where there is no run to wait for.
var commitTool = ia.Tool{Name: "commit", Description: "Commit your changes to your branch with a message. Nothing tests them: this repository has no CI of the platform.",
	InputSchema: schema(map[string]any{"message": str("the commit message, in the repository's style")}, "message")}

// toolsInfra are the tools for the infrastructure: the files, the sandbox
// and asking. Nothing about an app (moreTools leaves those out already).
func (j *job) toolsInfra(tools []ia.Tool) []ia.Tool {
	out := make([]ia.Tool, 0, len(tools))
	for _, t := range tools {
		switch t.Name {
		case "commit_and_test":
			t = commitTool
		case "deliver":
			t.Description = "Hand the encargo over to the person, once your changes are committed."
			t.InputSchema = schema(map[string]any{"summary": str("what you changed and why, what you checked and how, what nobody checked, and what the person does to apply it"), "by_hand": byHandSchema}, "summary")
		default:
			t.Description = sinPruebas(t.Description)
		}
		out = append(out, t)
	}
	return out
}

// sinPruebas is a text for the model that names commit_and_test, with the
// tool it has instead.
func sinPruebas(s string) string { return strings.ReplaceAll(s, "commit_and_test", "commit") }

// systemInfra is the system prompt for the infrastructure.
func (j *job) systemInfra(lang string) string {
	check := "You cannot run code here: read your change again with care, and look at how the files around it say the same thing."
	if j.offered() && slices.ContainsFunc(j.gateTools([]ia.Tool{runTool}), func(t ia.Tool) bool { return t.Name == "run" }) {
		check = "Check what you can with run, a sandbox with your branch and your uncommitted changes that reaches only the public internet: the repository's own checks, the syntax of what you changed, rendering its manifests. Files a command changes become your changes: leave no build output."
	}
	return fmt.Sprintf(`You are rendimiento's coding agent. rendimiento is a platform that builds, tests and deploys apps. A person asked for an encargo (a piece of work) about the infrastructure, which is of no app, and you do it on your own branch of the repository their cluster's configuration lives in, through tools: you read and change files and commit them.

How to work:
- Read before you change: find the files involved (search, list_files, read_file) and follow the repository's conventions and its AGENTS.md or CLAUDE.md, if it has them.
- Make the smallest change that does what was asked, in the style of what is around it. What is here reaches every app: do not touch what the encargo did not ask for.
- You only change files. You do not see the cluster, its nodes or its services, and nothing you do is applied: a person reviews your branch, merges it and applies it. Never say something was applied, restarted or fixed in the cluster.
- %s
- Nothing tests your branch after you: this repository has no CI of the platform. In your delivery, say what you checked and how, and what nobody has checked.
- Never write secrets (passwords, tokens, keys) into files. Never touch any branch but yours.
- When the change is whole, call commit, then deliver with a short summary for the person, in %s: what you changed and why, what you checked, what they should look at, how to apply it and how to go back. If the work is not in this repository (an app's code, something done by hand on a machine), is unclear or needs a decision, call give_up saying where it is and what is left, in %s.
- Work efficiently: this encargo was estimated at about %s, and you stop at %s, before a turn that would pass it, even in the middle of a change. Prefer search and reading parts of files over reading everything.`,
		check, lang, lang, ia.Dollars(j.budget/2), ia.Dollars(j.budget)) + j.permRule()
}

// commitInfra commits what changed, with no run to wait for.
func (j *job) commitInfra(ctx context.Context, message string) (string, bool) {
	if len(j.changed) == 0 && len(j.removed) == 0 && j.merging == "" {
		return "nothing changed since the last commit", true
	}
	if left := j.marked(); len(left) > 0 {
		return "these files still have conflict marks; resolve them first: " + strings.Join(left, ", "), true
	}
	sha, err := j.commit(ctx, strings.TrimSpace(message)+"\n\n"+j.say("Encargo %d, hecho por el agente de código de rendimiento.", "Encargo %d, done by rendimiento's coding agent.", j.e.ID))
	if err != nil {
		return "the commit failed: " + err.Error(), true
	}
	return fmt.Sprintf("committed %s. Nothing tests it here; you may deliver.", sha[:min(7, len(sha))]), false
}

// listoInfra is why the infrastructure's branch cannot be delivered yet, or
// "": it needs a commit of its own.
func (j *job) listoInfra(ctx context.Context) string {
	if j.lastSHA != "" {
		main, err := j.c.Repos.BranchSHA(ctx, j.app.InstallationID, j.app.Repo, j.app.DefaultBranch)
		if err != nil || main != j.lastSHA {
			return ""
		}
	}
	return "your branch has no commit yet; commit your changes first, or give_up if nothing here needs changing"
}

// avisoInfra is what every delivery about the infrastructure says.
func (j *job) avisoInfra() string {
	return j.say("Nada probó esta rama: rendimiento no corre pruebas en el repositorio de la infraestructura, y tampoco aplica el cambio. Revíselo antes de integrarlo.",
		"Nothing tested this branch: rendimiento runs no tests in the infrastructure's repository, and does not apply the change either. Review it before merging.")
}
