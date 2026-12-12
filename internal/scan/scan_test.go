package scan_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kazuki-oshino/decide/internal/decision"
	"github.com/kazuki-oshino/decide/internal/scan"
)

type recorder struct {
	inputs        []decision.Input
	rules         []decision.Question
	probabilities []float64
	err           error
}

func (r *recorder) Evaluate(_ context.Context, in decision.Input, qs []decision.Question) (decision.Result, error) {
	r.inputs = append(r.inputs, in)
	r.rules = qs
	var result decision.Result
	for _, q := range qs {
		a := decision.Answer{Name: q.Name, Type: q.Type}
		if len(r.probabilities) > 0 {
			a.Probability, r.probabilities = r.probabilities[0], r.probabilities[1:]
			if a.Probability < 0 {
				a.Type = "refusal"
			}
		}
		result.Answers = append(result.Answers, a)
	}
	return result, r.err
}

func run(t *testing.T, r *recorder, want int, jsonMode bool, stdin, mode string, args ...string) (string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	got := scan.Run(t.Context(), mode, args, strings.NewReader(stdin), &out, &diag, r, .8, jsonMode)
	if got != want {
		t.Fatalf("exit %d, want %d. stdout %q, stderr %q", got, want, out.String(), diag.String())
	}
	if want == 2 && diag.Len() == 0 {
		t.Error("診断がない")
	}
	return out.String(), diag.String()
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSearch(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "src/nested/code.go", strings.Repeat("line\n", 80)+"target\nend\n")
	for _, path := range []string{".hidden/other.go", "build/file", "node_modules/file", "secret.json", ".env", "cert.key"} {
		put(t, "src/"+path, "private")
	}
	put(t, "src/token.go", `const apiKey = "not-a-real-key"`)
	put(t, "src/data.bin", "abc\x00")
	put(t, "other.go", "private")
	if err := os.Symlink("../other.go", "src/link"); err != nil {
		t.Fatal(err)
	}
	r := &recorder{probabilities: []float64{0, .9}}
	out, diag := run(t, r, 0, true, "", "search", "src", "一致する？")
	if len(r.inputs) != 2 || r.inputs[1].Text != "target\nend\n" || r.rules[0].Instructions != "一致する？" {
		t.Fatal(r)
	}
	var got struct {
		Path, Name, Verdict string
		Start, End          int
		Probability         float64
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Path != "src/nested/code.go" || got.Start != 81 || got.End != 82 || got.Verdict != "yes" || got.Name != "match" || got.Probability != .9 {
		t.Fatal(out, err)
	}
	if !strings.Contains(diag, "token.go") || strings.Contains(diag, "not-a-real-key") {
		t.Fatal(diag)
	}
	run(t, r, 2, false, "", "files", "src/link", "?")
	run(t, r, 2, false, "", "files", "src/.hidden/other.go", "?")
	run(t, r, 2, false, "", "lint", "src/secret.json")
	if len(r.inputs) != 2 {
		t.Fatal(r.inputs)
	}
}

func TestLint(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "rules.yml", "rules:\n  - name: retry\n    question: リトライが欠けている？\n  - name: id\n    question: ID をログに出す？\n")
	diff := "diff --git a/p.go b/p.go\n--- a/p.go\n+++ b/p.go\n@@ -4,3 +4,4 @@ func x\n same\n-old\n+added\n+more\n same\n@@ -10,0 +12 @@\n+++i\n\\ No newline at end of file\n"
	r := &recorder{probabilities: []float64{0, 1, 0, 0}}
	out, _ := run(t, r, 0, false, diff, "lint", "--rules", "rules.yml")
	if !strings.HasPrefix(out, "p.go:5-6\tid\t") || len(r.inputs) != 2 || r.inputs[0].Text != "added\nmore\n" || r.inputs[1].Text != "++i\n" || r.rules[1].Type != "predicate" || r.rules[1].Instructions != "ID をログに出す？" {
		t.Fatal(out, r)
	}
	run(t, r, 1, false, "", "lint")
	run(t, r, 1, false, "--- a/file\n+++ /dev/null\n@@ -1 +0,0 @@\n-deleted\n", "lint")
	run(t, r, 2, false, "not a diff\n", "lint")
	run(t, r, 2, false, "+++ b/.env\n@@ -0,0 +1 @@\n+x\n", "lint")
	run(t, r, 2, false, "+++ b/file\n@@ -0,0 +1,2 @@\n+x\n", "lint")
	if len(r.inputs) != 2 {
		t.Fatal(r.inputs)
	}
}

func imageBody(t *testing.T, n int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, n, n))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestQA(t *testing.T) {
	t.Chdir(t.TempDir())
	old, current := imageBody(t, 1), imageBody(t, 2)
	put(t, "old/n/p.png", old)
	put(t, "new/n/p.png", current)
	put(t, "new/n/note.txt", "note")
	r := &recorder{}
	out, _ := run(t, r, 0, false, "", "qa", "--list", "--baseline", "old", "new")
	if !strings.Contains(out, "new/n/p.png") || !strings.Contains(out, "old/n/p.png") || len(r.inputs) != 0 {
		t.Fatal(out, r)
	}
	run(t, r, 1, false, "", "qa", "--baseline", "old", "new")
	if len(r.inputs) != 1 || len(r.inputs[0].Images) != 2 || string(r.inputs[0].Images[0]) != old || string(r.inputs[0].Images[1]) != current || len(r.rules) < 2 {
		t.Fatal(r)
	}
	r.probabilities = []float64{.9}
	out, _ = run(t, r, 0, false, "", "search", "--images", "new", "文字が見えるか？")
	if !strings.HasPrefix(out, "new/n/p.png\tmatch") || len(r.inputs) != 2 || len(r.inputs[1].Images) != 1 {
		t.Fatal(out, r)
	}
	put(t, "new/missing.png", current)
	run(t, r, 2, false, "", "qa", "--baseline", "old", "new")
	put(t, "fake.png", "a text file")
	run(t, r, 2, false, "", "images", "fake.png", "?")
	if len(r.inputs) != 2 {
		t.Fatal(r)
	}
}

func TestUncertain(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "a", "1")
	put(t, "b", "2")
	for _, p := range []float64{.5, -1} {
		r := &recorder{probabilities: []float64{1, p}}
		out, diag := run(t, r, 2, false, "", "lint", "a", "b")
		if !strings.Contains(out, "a:1-1") || !strings.Contains(diag, "a:1-1") {
			t.Fatal(out, diag)
		}
	}
	r := &recorder{err: errors.New("offline")}
	_, diag := run(t, r, 2, false, "", "files", "a", "?")
	if !strings.Contains(diag, "offline") {
		t.Fatal(diag)
	}
}

func TestRules(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, body := range []string{"", "rules: []", "rules: [{name: ok, question: x, typo: y}]", "rules: [{name: x, question: y}, {name: x, question: z}]", "rules: [{name: x}]", "rules: [{name: x, question: y}]\n---\nrules: []"} {
		put(t, "bad.yml", body)
		if _, err := scan.Rules("bad.yml"); err == nil {
			t.Fatalf("accepted %q", body)
		}
	}
}

func TestPreflight(t *testing.T) {
	t.Chdir(t.TempDir())
	r := &recorder{}
	put(t, "code.go", "func hello() {}")
	put(t, "large.go", strings.Repeat("x", (1<<20)+1))
	put(t, "lines.go", strings.Repeat("x\n", 80*128+1))
	put(t, "file.png", imageBody(t, 1))
	run(t, r, 2, false, "", "lint", "code.go", "large.go")
	run(t, r, 2, false, "", "lint", "lines.go")
	run(t, r, 2, false, "", "lint", "code.go", "file.png")
	run(t, r, 2, false, "", "lint", "code.go", "")
	run(t, r, 2, false, "", "files", "", "?")
	run(t, r, 2, false, "", "files", "code.go/..", "?")
	run(t, r, 2, false, "", "lint", "--rules", "", "code.go")
	run(t, r, 2, false, "", "qa", "--baseline", "", "file.png")
	run(t, r, 2, false, "+++ b/file\n@@ -0,0 +1 @@\n+API_KEY=something\n", "lint")
	if len(r.inputs) != 0 {
		t.Fatal("上限超過や無効な引数で送信した")
	}
}

func TestGitIgnoredTree(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	put(t, ".gitignore", "src/local/\nnotes.txt\n")
	put(t, "src/local/copy.go", "private")
	put(t, "src/notes.txt", "private")
	put(t, "src/main.go", "public")
	r := &recorder{}
	out, _ := run(t, r, 0, false, "", "search", "--list", "src", "test?")
	if strings.Contains(out, "notes") || strings.Contains(out, "local") {
		t.Fatal(out)
	}
	root, _ := filepath.Abs("src")
	run(t, r, 1, false, "", "search", root, "test?")
	if len(r.inputs) != 1 || r.inputs[0].Text != "public" {
		t.Fatal(r.inputs)
	}
}
