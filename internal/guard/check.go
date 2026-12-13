package guard

import (
	"context"
	"fmt"

	"github.com/thallesdaniell/agentic-delivery-lab/internal/gitops"
)

// MaxFindings limita a lista no detalhe da falha: o suficiente para entender, sem inundar o board.
const MaxFindings = 20

// Check confere um patch já aplicado ao índice de g: as regras do diff e as seções
// [tool.ruff*] e [tool.pytest*] do pyproject.toml entre HEAD e o índice.
// Não precisa de Python, por isso o publisher também roda (segunda barreira).
func Check(ctx context.Context, g gitops.Git, patch []byte) ([]string, error) {
	findings := Patch(patch)
	before, err := g.Show(ctx, "HEAD:pyproject.toml")
	if err != nil {
		return nil, err
	}
	after, err := g.Show(ctx, ":pyproject.toml")
	if err != nil {
		return nil, err
	}
	for _, s := range ToolSections(before, after) {
		findings = append(findings, fmt.Sprintf("pyproject.toml: seção [%s] alterada", s))
	}
	return findings, nil
}

// Summary junta os achados num texto só, cortado em MaxFindings.
func Summary(findings []string) string {
	out := ""
	for i, f := range findings {
		if i == MaxFindings {
			return out + fmt.Sprintf("; e mais %d", len(findings)-MaxFindings)
		}
		if i > 0 {
			out += "; "
		}
		out += f
	}
	return out
}
