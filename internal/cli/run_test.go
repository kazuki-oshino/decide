package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/kazuki-oshino/decide/internal/decision"
)

type mock func(decision.Input, []decision.Question) []decision.Answer

func (m mock) Evaluate(_ context.Context, i decision.Input, q []decision.Question) (decision.Result, error) {
	return decision.Result{Answers: m(i, q), InputTokens: 20}, nil
}

func call(api decision.Evaluator, in string, args ...string) (int, string, string) {
	var out, err bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(in), &out, &err, api)
	return code, out.String(), err.String()
}

func fixture(i decision.Input, q []decision.Question) []decision.Answer {
	a := decision.Answer{Type: q[0].Type, Name: q[0].Name, Probability: .97}
	switch strings.TrimSpace(i.Text) {
	case "no":
		a.Probability = .01
	case "maybe":
		a.Probability = .52
	case "refuse":
		a.Type = "refusal"
	}
	if a.Type == "choice" {
		a.Choice = q[0].Choices[0]
		a.Confidence = .91
	}
	if a.Type == "score" {
		a.Score = 3
		a.Confidence = .65
	}
	if len(q) > 1 {
		return append([]decision.Answer{a}, fixture(i, q[1:])...)
	}
	return []decision.Answer{a}
}

func TestCLI(t *testing.T) {
	for _, tc := range []struct {
		in, line string
		code     int
		want     string
	}{
		{"yes", "確認", 0, "yes"}, {"no", "ask 確認", 1, "no"}, {"maybe", "ask 確認", 2, "unknown"}, {"refuse", "ask 確認", 2, "unknown"},
		{"text", "classify 朝,昼,夜", 0, "朝"}, {"text", "score 明瞭さ", 0, "75"},
		{"text", "--json score 明瞭さ", 0, "\"score\":75"},
		{"yes\nno\nyes\n", "filter check", 0, "yes\nyes\n"},
		{"yes\nmaybe\n", "filter check", 2, "yes\n"},
		{"no\nno\n", "filter check", 1, ""},
		{"", "ask 確認", 2, ""}, {"text", "--threshold NaN ask x", 2, ""},
		{"text", "classify same,same", 2, ""},
		{"yes\nno\n", "--max-calls 1 filter test", 2, ""},
		{"{\"apple\":\"A\",\"cohere\":\"B\"}", "--json dictation", 0, "\"text\":\"A\""},
	} {
		code, out, err := call(mock(fixture), tc.in, strings.Fields(tc.line)...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("args %s got: %d %q %q", tc.line, code, out, err)
		}
	}
}

func TestDryRun(t *testing.T) {
	var called bool
	code, out, err := call(mock(func(i decision.Input, q []decision.Question) []decision.Answer { called = true; return nil }), "PRIVATE\nPRIVATE2\n", "--dry-run", "filter", "question")
	if called || code != 0 || out != "" || !strings.Contains(err, "2") || strings.Contains(err, "PRIVATE") {
		t.Fatalf("got: %d %q %q", code, out, err)
	}
}

func TestNoKeyWhenLocal(t *testing.T) {
	t.Setenv("OPENAI_API", "")
	t.Setenv("OPENAI_API_KEY", "")
	code, out, err := call(nil, "{\"type\":\"turn.started\"}\n{\"type\":\"turn.completed\"}\n", "--json", "watch", "--id", "example")
	if code != 0 || !strings.Contains(out, "\"complete\"") {
		t.Fatalf("got %d %q %q", code, out, err)
	}
	code, _, err = call(nil, "example", "ask", "q")
	if code != 2 || !strings.Contains(err, "OPENAI_API") {
		t.Fatalf("%d %s", code, err)
	}
}

func TestScanCostGuardBeforeSending(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("two.txt", []byte(strings.Repeat("line\n", 81)), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	api := mock(func(i decision.Input, qs []decision.Question) []decision.Answer { calls++; return fixture(i, qs) })
	code, _, msg := call(api, "", "--max-calls", "1", "search", "two.txt", "test?")
	if code != 2 || calls != 0 || !strings.Contains(msg, "--max-calls") {
		t.Fatalf("code %d, sent %d, %q", code, calls, msg)
	}
	code, _, msg = call(api, "", "--max-calls", "1", "--dry-run", "search", "two.txt", "test?")
	if code != 0 || calls != 0 || !strings.Contains(msg, "2 回") {
		t.Fatalf("code %d, sent %d, %q", code, calls, msg)
	}
}
