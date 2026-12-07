package platform

import (
	"context"
	"fmt"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// GitRemoto is where an app's repository lives and the platform's own
// credential for it ("user:password"): the GitHub App's installation
// token, or the connection's token on another forja. /git/ pushes and
// fetches with it for agents, who never see it (encargo 115).
func (p *Platform) GitRemoto(ctx context.Context, app *store.App) (string, string, error) {
	if app.InstallationID == 0 {
		return "", "", fmt.Errorf("%s has no installation on its forja", app.Name)
	}
	tok, err := p.repos(app).CloneToken(ctx, app.InstallationID)
	if err != nil {
		return "", "", err
	}
	if tok == "" {
		return "", "", fmt.Errorf("the forja gave no token for %s", app.Name)
	}
	cred := tok
	if !strings.Contains(tok, ":") {
		cred = "x-access-token:" + tok
	}
	return pipeline.Source{Repo: p.cloneURL(ctx, app)}.CloneURL(), cred, nil
}
