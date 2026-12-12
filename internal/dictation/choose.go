// Package dictation selects an existing transcript. It never generates replacement text.
package dictation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/kazuki-oshino/decide/internal/decision"
)

type Pair struct {
	Apple   string `json:"apple"`
	Cohere  string `json:"cohere"`
	Context string `json:"context,omitempty"`
}
type Selection struct {
	Text       string  `json:"text"`
	Source     string  `json:"source"`
	Fallback   bool    `json:"fallback"`
	Confidence float64 `json:"confidence,omitempty"`
	Reason     string  `json:"reason"`
}

var digits = regexp.MustCompile(`[\p{N}]+`)

func Choose(ctx context.Context, api decision.Evaluator, p Pair, threshold float64) (Selection, error) {
	a, c := strings.TrimSpace(p.Apple), strings.TrimSpace(p.Cohere)
	if a == "" && c == "" {
		return Selection{}, errors.New("認識候補がありません")
	}
	if c == "" {
		return Selection{Text: p.Apple, Source: "apple", Reason: "only"}, nil
	}
	out := Selection{Text: p.Cohere, Source: "cohere", Reason: "only"}
	if a == "" {
		return out, nil
	}
	if a == c {
		out.Reason = "same"
		return out, nil
	}
	// Recognition alone cannot resolve different numbers. Keep the final transcript locally.
	if strings.Join(digits.FindAllString(a, -1), " ") != strings.Join(digits.FindAllString(c, -1), " ") {
		out.Fallback, out.Reason = true, "numbers"
		return out, nil
	}
	body := fmt.Sprintf("候補A: %s\n候補B: %s", p.Apple, p.Cohere)
	if p.Context != "" {
		body += "\n文脈: " + p.Context
	}
	qs := []decision.Question{
		{Name: "which", Type: "choice", Choices: []string{"候補A", "候補B", "同等"}, Instructions: "どちらが日本語として自然な文か。明確な誤変換を含む方を避ける。大差なし、数値の差、音声がないと分からない場合は同等とする。"},
		{Name: "first", Type: "predicate", Instructions: "文脈上Bに明白な変換ミスがあり、Aに直すと自然な日本語になる。固有名詞、時刻、数字、意味が曖昧な差、単なる好みは除外。"},
	}
	r, err := api.Evaluate(ctx, decision.Input{Text: body}, qs)
	out.Fallback = true
	out.Reason = "api_error"
	if err != nil || len(r.Answers) != 2 {
		return out, nil
	}
	ans, correction := r.Answers[0], r.Answers[1]
	out.Confidence = ans.Confidence
	out.Reason = "uncertain"
	if ans.Type != "choice" || ans.Confidence < threshold {
		return out, nil
	}
	switch ans.Choice {
	case "候補A":
		if correction.Type != "predicate" || correction.Probability < threshold {
			return out, nil
		}
		out.Text, out.Source = p.Apple, "apple"
		out.Confidence = min(ans.Confidence, correction.Probability)
	case "候補B":
	default:
		return out, nil
	}
	out.Reason, out.Fallback = "choice", false
	return out, nil
}
