package cli

import (
	"context"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"testing"
	"time"
)

func TestMCPTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, b := mcp.NewInMemoryTransports()
	svc, err := server(mock(fixture), .8).Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	cli, err := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	tools, err := cli.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatalf("%v: %v", err, tools)
	}
	for _, tc := range []struct{ tool, key, want string }{
		{"decide_ask", "verdict", "yes"}, {"decide_classify", "choice", "software"}, {"decide_score", "score", "75"},
	} {
		args := map[string]any{"text": "example", "question": "fixture"}
		if tc.tool == "decide_classify" {
			args["choices"] = []string{"software", "weather"}
		}
		got, err := cli.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: args})
		if err != nil || got.IsError {
			t.Fatalf("call %v: %v", got, err)
		}
		data, ok := got.StructuredContent.(map[string]any)
		if !ok || fmt.Sprint(data[tc.key]) != tc.want {
			t.Fatalf("wrong structured result %v", got)
		}
	}
}
