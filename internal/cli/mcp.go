package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/kazuki-oshino/decide/internal/decision"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolInput struct {
	Text     string   `json:"text" jsonschema:"Text to send to the OpenAI Decisions API"`
	Question string   `json:"question" jsonschema:"The condition or rubric to evaluate"`
	Choices  []string `json:"choices,omitempty" jsonschema:"Labels for classify only"`
}

func server(api decision.Evaluator, threshold float64) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "decide", Version: "0.1.0"}, nil)
	for _, item := range []struct{ mode, desc string }{
		{"ask", "Return yes, no or unknown for a condition."},
		{"classify", "Choose among the supplied choices. Provide at least two distinct labels."},
		{"score", "Return a 0-100 rating. A larger value means the input meets the criterion better."},
	} {
		mcp.AddTool(s, &mcp.Tool{Name: "decide_" + item.mode, Description: item.desc + " Sends supplied text and instructions to OpenAI. No file or command access."},
			func(ctx context.Context, _ *mcp.CallToolRequest, p toolInput) (*mcp.CallToolResult, any, error) {
				if strings.TrimSpace(p.Text) == "" || strings.TrimSpace(p.Question) == "" || len(p.Text)+len(p.Question) > 256<<10 {
					return nil, nil, errors.New("text と question を合計256 KiB以内で指定してください")
				}
				q := predicate("check", p.Question)
				if item.mode == "score" {
					q = score(p.Question)
				}
				if item.mode == "classify" {
					if len(p.Choices) < 2 {
						return nil, nil, errors.New("choices は必須です")
					}
					var err error
					q, err = classify(p.Question, p.Choices)
					if err != nil {
						return nil, nil, err
					}
				} else if len(p.Choices) > 0 {
					return nil, nil, errors.New("choices は classify 専用です")
				}
				res, err := api.Evaluate(ctx, decision.Input{Text: p.Text}, []decision.Question{q})
				if err != nil {
					return nil, nil, err
				}
				data, _, _ := format(res.Answers[0], threshold)
				return nil, data, nil
			})
	}
	return s
}

func serve(ctx context.Context, api decision.Evaluator, threshold float64) error {
	return server(api, threshold).Run(ctx, &mcp.StdioTransport{})
}
