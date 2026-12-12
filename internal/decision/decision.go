package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	endpoint         = "https://api.openai.com/v1/decisions"
	model            = "gpt-6-luna"
	clientTimeout    = 30 * time.Second
	maxResponseBytes = 16 << 20
)

type Question struct {
	Name         string
	Type         string
	Instructions string
	Choices      []string
	Levels       []string
}

type Answer struct {
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Probability   float64  `json:"probability"`
	Choice        string   `json:"choice"`
	Confidence    float64  `json:"confidence"`
	Score         float64  `json:"score"`
	Probabilities []Option `json:"probabilities"`
}

type Option struct {
	Value       string  `json:"value"`
	Probability float64 `json:"probability"`
}

type Input struct {
	Text   string
	Images [][]byte
	JSON   json.RawMessage
}

type Result struct {
	Answers     []Answer
	InputTokens int
}

type Evaluator interface {
	Evaluate(context.Context, Input, []Question) (Result, error)
}

type evaluator struct {
	key    string
	client *http.Client
}

func New() (Evaluator, error) {
	key := strings.TrimSpace(os.Getenv("OPENAI_API"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	if key == "" {
		return nil, errors.New("OPENAI_API または OPENAI_API_KEY を設定してください")
	}
	if strings.ContainsAny(key, "\r\n") {
		return nil, errors.New("API キーに改行が含まれています")
	}
	return newEvaluator(key, nil), nil
}

func newEvaluator(key string, transport http.RoundTripper) *evaluator {
	return &evaluator{key: key, client: &http.Client{
		Transport: transport,
		Timeout:   clientTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (e *evaluator) Evaluate(ctx context.Context, input Input, questions []Question) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	payload, err := encodeRequest(input, questions)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Result{}, errors.New("Decision API のリクエストを作成できません")
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.key)

	resp, err := e.client.Do(req)
	if err != nil {
		return Result{}, requestFailure(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, fmt.Errorf("Decision API が HTTP %d を返しました", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return Result{}, requestFailure(err)
	}
	if len(body) > maxResponseBytes {
		return Result{}, errors.New("Decision API の応答が大きすぎます")
	}
	return decodeResult(body, questions)
}

func requestFailure(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return errors.New("Decision API との通信に失敗しました")
	}
}

func Verdict(probability, threshold float64) string {
	switch {
	case probability >= threshold:
		return "yes"
	case 1-probability >= threshold:
		return "no"
	default:
		return "unknown"
	}
}
