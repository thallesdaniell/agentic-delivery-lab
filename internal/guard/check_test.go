package guard

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thallesdaniell/agentic-delivery-lab/internal/gitops"
)

// Check num repositório local: o patch staged é conferido contra o HEAD, sem rede.
func TestCheckStagedPatch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não instalado")
	}
	ctx := context.Background()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("pyproject.toml", "[project]\nname = \"x\"\n\n[tool.ruff.lint]\nselect = [\"E\", \"F\"]\n")
	write("tests/test_a.py", "def test_a():\n    assert True\n\n\ndef test_b():\n    assert True\n")
	git("add", ".")
	git("commit", "-qm", "init")

	g := gitops.Git{Dir: dir}

	// Um patch legítimo: teste novo e dependência nova.
	write("pyproject.toml", "[project]\nname = \"x\"\ndependencies = [\"httpx\"]\n\n[tool.ruff.lint]\nselect = [\"E\", \"F\"]\n")
	write("tests/test_a.py", "def test_a():\n    assert True\n\n\ndef test_b():\n    assert True\n\n\ndef test_c():\n    assert True\n")
	patch, _, err := g.StagedPatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Check(ctx, g, patch); err != nil || len(got) != 0 {
		t.Fatalf("patch legítimo: %v %v", got, err)
	}

	// Enfraquecido: o ruff perde o F e o test_b some.
	write("pyproject.toml", "[project]\nname = \"x\"\n\n[tool.ruff.lint]\nselect = [\"E\"]\n")
	write("tests/test_a.py", "def test_a():\n    assert True\n")
	patch, _, err = g.StagedPatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Check(ctx, g, patch)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"pyproject.toml: seção [tool.ruff.lint] alterada", "tests/test_a.py: 1 função(ões) de teste a menos"} {
		if !strings.Contains(joined, want) {
			t.Errorf("faltou %q em %v", want, got)
		}
	}
}

func TestSummaryCuts(t *testing.T) {
	var many []string
	for i := 0; i < MaxFindings+3; i++ {
		many = append(many, "x")
	}
	if got := Summary(many); !strings.HasSuffix(got, "; e mais 3") {
		t.Fatalf("got %q", got)
	}
}
