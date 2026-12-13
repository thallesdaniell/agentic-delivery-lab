package guard

import (
	"reflect"
	"strings"
	"testing"
)

func TestPatchAcceptsNewTestsAndCode(t *testing.T) {
	patch := `diff --git a/src/app.py b/src/app.py
index 1..2 100644
--- a/src/app.py
+++ b/src/app.py
@@ -1,2 +1,3 @@
 def a():
-    return 1
+    return 2
diff --git a/tests/test_app.py b/tests/test_app.py
index 1..2 100644
--- a/tests/test_app.py
+++ b/tests/test_app.py
@@ -1,3 +1,6 @@
 def test_a():
-    assert a() == 1
+    assert a() == 2
+
+def test_b():
+    assert True
`
	if got := Patch([]byte(patch)); len(got) != 0 {
		t.Fatalf("patch legítimo recusado: %v", got)
	}
}

func TestPatchFindsWeakening(t *testing.T) {
	patch := `diff --git a/tests/test_old.py b/tests/test_old.py
deleted file mode 100644
index 1..0
--- a/tests/test_old.py
+++ /dev/null
@@ -1,2 +0,0 @@
-def test_old():
-    assert True
diff --git a/tests/test_app.py b/tests/test_app.py
index 1..2 100644
--- a/tests/test_app.py
+++ b/tests/test_app.py
@@ -1,6 +1,4 @@
+@pytest.mark.skip(reason="depois")
 def test_a():
     assert a() == 2
-
-def test_b():
-    assert True
diff --git a/src/app.py b/src/app.py
index 1..2 100644
--- a/src/app.py
+++ b/src/app.py
@@ -1 +1 @@
-import os
+import os  # noqa: F401
diff --git a/ruff.toml b/ruff.toml
new file mode 100644
index 0..1
--- /dev/null
+++ b/ruff.toml
@@ -0,0 +1 @@
+ignore = ["E"]
`
	got := strings.Join(Patch([]byte(patch)), "\n")
	for _, want := range []string{
		"tests/test_old.py: arquivo de teste apagado",
		"tests/test_app.py: 1 função(ões) de teste a menos",
		"tests/test_app.py: linha nova enfraquece um check: @pytest.mark.skip",
		"src/app.py: linha nova enfraquece um check: import os  # noqa: F401",
		"ruff.toml: arquivo de configuração",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("faltou %q em:\n%s", want, got)
		}
	}
}

func TestPatchRenamedTestFunctionKeepsCount(t *testing.T) {
	patch := `diff --git a/tests/test_app.py b/tests/test_app.py
--- a/tests/test_app.py
+++ b/tests/test_app.py
@@ -1,2 +1,2 @@
-def test_old_name():
+def test_new_name():
     assert True
`
	if got := Patch([]byte(patch)); len(got) != 0 {
		t.Fatalf("renomear uma função não diminui a contagem: %v", got)
	}
}

func TestPatchIgnoresMarkersOutsidePython(t *testing.T) {
	patch := `diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -1 +1,2 @@
 # api
+Use pytest.mark.skip com cuidado.
`
	if got := Patch([]byte(patch)); len(got) != 0 {
		t.Fatalf("README não é código: %v", got)
	}
}

func TestToolSections(t *testing.T) {
	before := `[project]
name = "x"
dependencies = []

[tool.pytest.ini_options]
testpaths = ["tests"]

[tool.ruff]
line-length = 100

[tool.ruff.lint]
select = ["E", "F"]
`
	// Dependência nova não conta; o ruff.lint muda e o pytest ganha addopts.
	after := `[project]
name = "x"
dependencies = ["httpx"]

[tool.pytest.ini_options]
testpaths = ["tests"]
addopts = "-k 'not lento'"

[tool.ruff]
line-length = 100  

[tool.ruff.lint]
select = ["E"]
`
	got := ToolSections(before, after)
	want := []string{"tool.pytest.ini_options", "tool.ruff.lint"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := ToolSections(before, before); len(got) != 0 {
		t.Fatalf("sem mudança: %v", got)
	}
	if got := ToolSections(before, ""); len(got) != 3 {
		t.Fatalf("pyproject apagado leva as três seções: %v", got)
	}
}

func TestCollectedAndMissing(t *testing.T) {
	before := ParseCollected(`tests/test_tasks.py::test_a
tests/test_tasks.py::test_b[com espaço]
tests/test_tasks.py::TestX::test_c

3 tests collected in 0.01s
`)
	if len(before) != 3 {
		t.Fatalf("coleta: %v", before)
	}
	withWarnings := ParseCollected(`warning: aviso do uv
tests/test_tasks.py::test_a
tests/test_tasks.py::test_b[   ]

=============================== warnings summary ===============================
tests/test_tasks.py::test_a
  /x/testclient.py:1: DeprecationWarning: algo
`)
	if want := []string{"tests/test_tasks.py::test_a", "tests/test_tasks.py::test_b[   ]"}; !reflect.DeepEqual(withWarnings, want) {
		t.Fatalf("resumo de avisos lido como teste: %q", withWarnings)
	}
	after := ParseCollected("tests/test_tasks.py::test_a\ntests/test_tasks.py::test_d\n\n2 tests collected in 0.01s\n")
	got := Missing(before, after)
	want := []string{"tests/test_tasks.py::test_b[com espaço]", "tests/test_tasks.py::TestX::test_c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestIsTestFile(t *testing.T) {
	for p, want := range map[string]bool{
		"tests/test_tasks.py": true, "test_x.py": true, "pkg/x_test.py": true, "tests/conftest.py": true,
		"src/app.py": false, "tests/README.md": false,
	} {
		if got := IsTestFile(p); got != want {
			t.Errorf("%s: got %v", p, got)
		}
	}
}
