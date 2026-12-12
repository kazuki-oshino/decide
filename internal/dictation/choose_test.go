package dictation

import (
	"context"
	"errors"
	"testing"

	"github.com/kazuki-oshino/decide/internal/decision"
)

type fake struct {
	calls  int
	answer decision.Answer
	err    error
}

func (f *fake) Evaluate(_ context.Context, in decision.Input, qs []decision.Question) (decision.Result, error) {
	f.calls++
	if len(qs) != 2 || qs[0].Type != "choice" || len(qs[0].Choices) != 3 || len(in.Text) == 0 || qs[1].Type != "predicate" {
		panic("bad choice request")
	}
	return decision.Result{Answers: []decision.Answer{f.answer, {Type: "predicate", Probability: 0.98}}}, f.err
}

func TestChoice(t *testing.T) {
	for _, tt := range []struct {
		apple, cohere, choice string
		conf                  float64
		fail                  bool
		want                  string
		calls                 int
		fallback              bool
	}{
		{"10時", "11時", "候補A", .99, false, "11時", 0, true},
		{"同じ", "同じ", "", 0, false, "同じ", 0, false},
		{"", "既定", "", 0, false, "既定", 0, false},
		{"Apple", "Cohere", "候補A", .95, false, "Apple", 1, false},
		{"Apple", "Cohere", "候補B", .95, false, "Cohere", 1, false},
		{"Apple", "Cohere", "候補A", .99, false, "Apple", 1, false},
		{"Apple", "Cohere", "候補A", .55, false, "Cohere", 1, true},
		{"Apple", "Cohere", "同等", .99, false, "Cohere", 1, true},
		{"Apple", "Cohere", "", 0, true, "Cohere", 1, true},
	} {
		f := &fake{answer: decision.Answer{Type: "choice", Choice: tt.choice, Confidence: tt.conf}}
		if tt.fail {
			f.err = errors.New("offline")
		}
		got, err := Choose(context.Background(), f, Pair{Apple: tt.apple, Cohere: tt.cohere}, .8)
		if err != nil || got.Text != tt.want || f.calls != tt.calls || tt.fallback != got.Fallback {
			t.Errorf("%+v: %+v %v", tt, got, err)
		}
	}
}
