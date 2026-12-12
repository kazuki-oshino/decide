package decision

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	defer request.Body.Close()
	return fn(request)
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestEvaluateText(t *testing.T) {
	client := newEvaluator("fixture-key", roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() != "https://api.openai.com/v1/decisions" || request.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", request.Method, request.URL)
		}
		if request.Header.Get("Authorization") != "Bearer fixture-key" || request.Header.Get("Content-Type") != "application/json" {
			t.Fatal("missing required request headers")
		}
		var body any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		var want any
		if err := json.Unmarshal([]byte(`{
			"model": "gpt-6-luna", "input": "テキスト",
			"questions": [{"type": "predicate", "name": "q", "instructions": "yes?"}]
		}`), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("request = %#v, want %#v", body, want)
		}
		return response(200, `{"answers":[{"type":"predicate","name":"q","probability":0}],"usage":{"input_tokens":42}}`), nil
	}))
	got, err := client.Evaluate(context.Background(), Input{Text: "テキスト"}, []Question{
		{Name: "q", Type: "predicate", Instructions: "yes?"},
	})
	want := Result{Answers: []Answer{{Type: "predicate", Name: "q", Probability: 0}}, InputTokens: 42}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Evaluate = %+v, %v, want %+v", got, err, want)
	}
}

func TestEvaluateRichInputAndMixedAnswers(t *testing.T) {
	client := newEvaluator("fixture-key", roundTripFunc(func(request *http.Request) (*http.Response, error) {
		var got, want any
		if err := json.NewDecoder(request.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(`{
			"model":"gpt-6-luna",
			"input":[{"type":"message","role":"user","content":[
				{"type":"input_text","text":"説明"},
				{"type":"input_json","data":[{"id":1}]},
				{"type":"input_image","image_url":"data:image/png;base64,iVBORw0KGgo="}
			]}],
			"questions":[
				{"type":"choice","name":"c","instructions":"","choices":[{"value":"a"},{"value":"b"}]},
				{"type":"score","name":"s","instructions":"","levels":[{"label":"low"},{"label":"high"}]},
				{"type":"predicate","name":"p","instructions":""}
			]
		}`), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request = %#v, want %#v", got, want)
		}
		return response(200, `{"answers":[
			{"type":"choice","name":"c","choice":"a","confidence":0.9,"probabilities":[{"value":"a","probability":0.9}]},
			{"type":"score","name":"s","score":1.75,"confidence":0.8,"probabilities":[{"label":"high","value":2,"probability":0.8}]},
			{"type":"refusal","name":"p"}
		]}`), nil
	}))
	got, err := client.Evaluate(context.Background(), Input{
		Text: "説明", JSON: json.RawMessage(`[{"id":1}]`),
		Images: [][]byte{{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}},
	}, []Question{
		{Name: "c", Type: "choice", Choices: []string{"a", "b"}},
		{Name: "s", Type: "score", Levels: []string{"low", "high"}},
		{Name: "p", Type: "predicate"},
	})
	want := Result{Answers: []Answer{
		{Type: "choice", Name: "c", Choice: "a", Confidence: 0.9, Probabilities: []Option{{Value: "a", Probability: 0.9}}},
		{Type: "score", Name: "s", Score: 1.75, Confidence: 0.8, Probabilities: []Option{{Value: "high", Probability: 0.8}}},
		{Type: "refusal", Name: "p"},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Evaluate = %+v, %v, want %+v", got, err, want)
	}
}

func TestEvaluateRejectsMalformedAnswers(t *testing.T) {
	for name, body := range map[string]string{
		"missing answer":      `{"answers":[]}`,
		"wrong answer name":   `{"answers":[{"name":"other","type":"predicate","probability":0.5}]}`,
		"wrong answer type":   `{"answers":[{"type":"choice","name":"q","choice":"a","confidence":0.5,"probabilities":[]}]}`,
		"missing probability": `{"answers":[{"type":"predicate","name":"q"}]}`,
		"invalid probability": `{"answers":[{"type":"predicate","name":"q","probability":1.1}]}`,
		"trailing data":       `{"answers":[{"type":"predicate","name":"q","probability":0.5}]}{}`,
	} {
		t.Run(name, func(t *testing.T) {
			client := newEvaluator("fixture-key", roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(200, body), nil
			}))
			got, err := client.Evaluate(context.Background(), Input{}, []Question{{Name: "q", Type: "predicate"}})
			if err == nil || len(got.Answers) != 0 {
				t.Fatalf("Evaluate = %+v, %v", got, err)
			}
		})
	}
}

func TestEvaluateNeverFollowsRedirectAndSanitizesFailures(t *testing.T) {
	for name, simulate := range map[string]roundTripFunc{
		"redirect": func(*http.Request) (*http.Response, error) {
			redirect := response(307, "fixture-secret")
			redirect.Header.Set("Location", "https://unrelated.invalid/fixture-secret")
			return redirect, nil
		},
		"status":       func(*http.Request) (*http.Response, error) { return response(429, "fixture-secret"), nil },
		"transport":    func(*http.Request) (*http.Response, error) { return nil, errors.New("fixture-secret") },
		"bad response": func(*http.Request) (*http.Response, error) { return response(200, "fixture-secret"), nil },
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			client := newEvaluator("fixture-secret", roundTripFunc(func(request *http.Request) (*http.Response, error) {
				calls++
				return simulate(request)
			}))
			_, err := client.Evaluate(context.Background(), Input{Text: "fixture-secret"}, []Question{{Type: "predicate"}})
			if calls != 1 || err == nil || strings.Contains(err.Error(), "fixture-secret") {
				t.Fatalf("Evaluate attempted %d requests, error = %v", calls, err)
			}
		})
	}
}

func TestEvaluateRespectsContextDeadline(t *testing.T) {
	client := newEvaluator("fixture-key", roundTripFunc(func(request *http.Request) (*http.Response, error) {
		<-request.Context().Done()
		return nil, request.Context().Err()
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := client.Evaluate(ctx, Input{}, []Question{{Type: "predicate"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Evaluate error = %v, want deadline exceeded", err)
	}
}

func TestEvaluateRejectsInvalidInputBeforeSending(t *testing.T) {
	client := newEvaluator("fixture-key", roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached transport")
		return nil, nil
	}))
	for _, input := range []Input{
		{JSON: json.RawMessage(`["secret"]`)},
		{JSON: json.RawMessage(`null`)},
		{Images: [][]byte{[]byte("secret")}},
	} {
		_, err := client.Evaluate(context.Background(), input, []Question{{Type: "predicate"}})
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("Evaluate error = %v, want sanitized validation error", err)
		}
	}
}

func TestVerdict(t *testing.T) {
	for _, tc := range []struct {
		probability float64
		want        string
	}{{0.8, "yes"}, {0.2, "no"}, {0.201, "unknown"}, {0.799, "unknown"}} {
		if got := Verdict(tc.probability, 0.8); got != tc.want {
			t.Errorf("Verdict(%g, 0.8) = %s, want %s", tc.probability, got, tc.want)
		}
	}
}
