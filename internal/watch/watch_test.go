package watch

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kazuki-oshino/decide/internal/decision"
)

const start = "{\"type\":\"turn.started\"}\n"
const end = "{\"type\":\"turn.completed\"}\n"
const msg = "{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"これで進めてよいですか？\"}}\n"
const fail = "{\"type\":\"item.completed\",\"item\":{\"type\":\"command_execution\",\"command\":\"go test ./...\",\"exit_code\":1,\"aggregated_output\":\"never send this\"}}\n"

const change = `{"type":"item.completed","item":{"type":"file_change","status":"completed"}}` + "\n"
const pass = `{"type":"item.completed","item":{"type":"command_execution","command":"go test ./...","exit_code":0}}` + "\n"

func TestStream(t *testing.T) {
	for _, tt := range []struct {
		s, status string
		bad       bool
	}{
		{start + end, "complete", false}, {start, "incomplete", true},
		{"", "incomplete", true}, {"bad\n", "incomplete", true},
		{start + msg + end, "attention", false},
		{start + pass + change + end, "review", false},
		{start + change + pass + end, "complete", false},
		{start + change + pass + fail + end, "review", false},
		{start + fail + pass + end, "complete", false},
		{start + fail + fail + fail + end, "review", false},
		{start + "{\"type\":\"turn.failed\"}\n", "failed", true},
		{start + msg + end + start + end, "complete", false},
		{start + msg + end + start, "incomplete", true},
	} {
		var events []Event
		err := Monitor(context.Background(), strings.NewReader(tt.s), Options{ID: "job"}, func(e Event) error { events = append(events, e); return nil })
		if (err != nil) != tt.bad || len(events) == 0 || events[len(events)-1].Status != tt.status {
			t.Errorf("%s: %#v %v", tt.s, events, err)
		}
		b, _ := json.Marshal(events)
		if strings.Contains(string(b), "never send") || strings.Contains(string(b), "進めて") {
			t.Fatal("leaked event")
		}
	}
}

type fakeAI struct{ t *testing.T }

func (f fakeAI) Evaluate(_ context.Context, i decision.Input, qs []decision.Question) (decision.Result, error) {
	if strings.Contains(string(i.JSON)+i.Text, "never send") || len(qs) < 2 {
		f.t.Fatal("unexpected audit payload")
	}
	var out decision.Result
	for _, q := range qs {
		a := decision.Answer{Name: q.Name, Type: "predicate"}
		if q.Name == "unresolved" {
			a.Probability = .96
		}
		out.Answers = append(out.Answers, a)
	}
	return out, nil
}

func TestReview(t *testing.T) {
	var last Event
	err := Monitor(context.Background(), strings.NewReader(start+fail+msg+end), Options{ID: "run", API: fakeAI{t}, Threshold: .8}, func(e Event) error { last = e; return nil })
	if err != nil || last.Status != "review" {
		t.Fatalf("%+v %v", last, err)
	}
}
