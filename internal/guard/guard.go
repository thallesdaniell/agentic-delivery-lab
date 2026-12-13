// Package guard confere se o patch do agente enfraquece testes ou validações (ADR 0013).
// A regra também está no prompt; aqui ela vira barreira: o run falha com weakened_checks.
package guard

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// configFiles são arquivos de configuração do ruff e do pytest que o agente não altera.
// O pyproject.toml fica de fora: ele pode ganhar dependência, e só as seções [tool.ruff*]
// e [tool.pytest*] são conferidas (ver ToolSections).
var configFiles = map[string]bool{
	"ruff.toml":  true,
	".ruff.toml": true,
	"pytest.ini": true,
	"tox.ini":    true,
	"setup.cfg":  true,
}

var (
	testDef = regexp.MustCompile(`^\s*(async\s+)?def\s+test\w*\s*\(`)
	// Marcadores que pulam, toleram ou tiram teste da coleta, e supressões do ruff.
	weakening = regexp.MustCompile(`\bmark\.(skip|skipif|xfail)\b|\bpytest\.(skip|xfail|importorskip)\s*\(|` +
		`\bunittest\.skip|\b__test__\s*=\s*False\b|\bcollect_ignore(_glob)?\b|\bpytest_ignore_collect\b|#\s*(ruff:\s*)?noqa\b`)
)

// IsTestFile diz se o caminho é de um arquivo de teste do pytest.
func IsTestFile(p string) bool {
	if !strings.HasSuffix(p, ".py") {
		return false
	}
	base := path.Base(p)
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") ||
		strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/")
}

type fileDiff struct {
	path           string
	deleted        bool
	addedTests     int
	removedTests   int
	weakeningLines []string
}

// Patch lê um patch do git (diff --binary) e devolve, em texto, cada forma de enfraquecer
// os checks que ele traz: arquivo de teste apagado, função de teste a menos, marcador de
// skip/xfail, noqa, ou arquivo de configuração do ruff e do pytest alterado.
func Patch(patch []byte) []string {
	var files []*fileDiff
	var cur *fileDiff
	inHunk := false
	for _, line := range strings.Split(string(patch), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			cur = &fileDiff{path: bPath(line)}
			files = append(files, cur)
			inHunk = false
			continue
		case cur == nil:
			continue
		case !inHunk && strings.HasPrefix(line, "deleted file mode"):
			cur.deleted = true
			continue
		case !inHunk && strings.HasPrefix(line, "rename to "):
			cur.path = strings.TrimPrefix(line, "rename to ")
			continue
		case strings.HasPrefix(line, "@@"):
			inHunk = true
			continue
		case !inHunk:
			continue
		}
		if !strings.HasSuffix(cur.path, ".py") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			body := line[1:]
			if testDef.MatchString(body) {
				cur.addedTests++
			}
			if weakening.MatchString(body) {
				cur.weakeningLines = append(cur.weakeningLines, strings.TrimSpace(body))
			}
		case strings.HasPrefix(line, "-"):
			if testDef.MatchString(line[1:]) {
				cur.removedTests++
			}
		}
	}

	var out []string
	for _, f := range files {
		switch {
		case configFiles[path.Base(f.path)]:
			out = append(out, fmt.Sprintf("%s: arquivo de configuração do ruff ou do pytest alterado", f.path))
			continue
		case f.deleted && IsTestFile(f.path):
			out = append(out, fmt.Sprintf("%s: arquivo de teste apagado", f.path))
			continue
		}
		if n := f.removedTests - f.addedTests; n > 0 && IsTestFile(f.path) {
			out = append(out, fmt.Sprintf("%s: %d função(ões) de teste a menos", f.path, n))
		}
		for _, l := range f.weakeningLines {
			out = append(out, fmt.Sprintf("%s: linha nova enfraquece um check: %s", f.path, l))
		}
	}
	return out
}

// bPath tira o caminho de destino de "diff --git a/x b/x".
func bPath(header string) string {
	if i := strings.LastIndex(header, " b/"); i >= 0 {
		return header[i+3:]
	}
	return header
}

// ToolSections devolve as seções [tool.ruff*] e [tool.pytest*] de um pyproject.toml
// que mudaram entre o antes e o depois. Arquivo ausente conta como vazio.
func ToolSections(before, after string) []string {
	b, a := toolSections(before), toolSections(after)
	seen := map[string]bool{}
	var changed []string
	for name := range b {
		seen[name] = true
		if b[name] != a[name] {
			changed = append(changed, name)
		}
	}
	for name := range a {
		if !seen[name] {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	return changed
}

func toolSections(toml string) map[string]string {
	out := map[string]string{}
	current := ""
	var body []string
	flush := func() {
		if current != "" {
			out[current] = strings.Join(body, "\n")
		}
	}
	for _, raw := range strings.Split(toml, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			flush()
			name := strings.Trim(line, "[] ")
			current, body = "", nil
			if strings.HasPrefix(name, "tool.ruff") || strings.HasPrefix(name, "tool.pytest") {
				current = name
			}
			continue
		}
		if current != "" && line != "" && !strings.HasPrefix(line, "#") {
			body = append(body, line)
		}
	}
	flush()
	return out
}

// ParseCollected lê a saída de "pytest --collect-only -q" e devolve os IDs dos testes.
// Os IDs vêm primeiro, um por linha; a primeira linha vazia depois deles encerra a lista,
// para o resumo de avisos que vem em seguida não ser lido como teste.
func ParseCollected(out string) []string {
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			if len(ids) > 0 {
				break
			}
			continue
		}
		if strings.Contains(line, "::") && !strings.HasPrefix(line, " ") {
			ids = append(ids, line)
		}
	}
	return ids
}

// Missing devolve os testes coletados antes que não aparecem depois.
func Missing(before, after []string) []string {
	now := map[string]bool{}
	for _, id := range after {
		now[id] = true
	}
	var gone []string
	for _, id := range before {
		if !now[id] {
			gone = append(gone, id)
		}
	}
	return gone
}
