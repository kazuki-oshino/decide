package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/kazuki-oshino/decide/internal/decision"
)

// session keeps counters only. Input, questions, answers and keys never enter the usage report.
type session struct {
	mu                                      sync.Mutex
	api                                     decision.Evaluator
	dry                                     bool
	max                                     int
	timeout                                 time.Duration
	calls, questions, tokens, images, bytes int
}

func (s *session) CheckCalls(n int) error {
	if !s.dry && n > s.max {
		return fmt.Errorf("予定 %d 回が --max-calls %d を超えます。未送信です", n, s.max)
	}
	return nil
}

func (s *session) Evaluate(ctx context.Context, in decision.Input, qs []decision.Question) (decision.Result, error) {
	s.mu.Lock()
	if !s.dry && s.calls >= s.max {
		s.mu.Unlock()
		return decision.Result{}, errors.New("呼び出し上限に達しました。範囲を絞るか --max-calls を指定してください")
	}
	if s.api == nil && !s.dry {
		api, err := decision.New()
		if err != nil {
			s.mu.Unlock()
			return decision.Result{}, err
		}
		s.api = api
	}
	s.calls++
	s.images += len(in.Images)
	s.questions += len(qs)
	s.bytes += len(in.Text) + len(in.JSON)
	for _, i := range in.Images {
		s.bytes += len(i)
	}
	api := s.api
	s.mu.Unlock()
	if s.dry {
		var r decision.Result
		for _, q := range qs {
			a := decision.Answer{Name: q.Name, Type: q.Type, Confidence: 1}
			if len(q.Choices) > 0 {
				a.Choice = q.Choices[0]
			}
			r.Answers = append(r.Answers, a)
		}
		return r, nil
	}
	c, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	res, err := api.Evaluate(c, in, qs)
	s.mu.Lock()
	s.tokens += res.InputTokens
	s.mu.Unlock()
	return res, err
}

func (s *session) report(w io.Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dry {
		fmt.Fprintf(w, "送信なし • 予定 %d 回 / %d 問 / 入力 %d B / 画像 %d 枚\n", s.calls, s.questions, s.bytes, s.images)
		return
	}
	fmt.Fprintf(w, "呼び出し %d 回 / %d 問 / 応答で確認した入力 %d tokens\n", s.calls, s.questions, s.tokens)
}
