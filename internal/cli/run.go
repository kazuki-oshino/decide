package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kazuki-oshino/decide/internal/decision"
	"github.com/kazuki-oshino/decide/internal/dictation"
	"github.com/kazuki-oshino/decide/internal/scan"
)

const help = `decide   文章・コード・画面の判定

使い方   decide [共通オプション] コマンド [引数]
  ask '質問'                       標準入力を判定。ask は省略可
  filter '条件'                    条件を満たす行を入力順に出力
  classify '分類1,分類2,その他'    分類を1つ選ぶ
  score '評価基準'                 5段階の期待値を0〜100で表示
  image PATH '質問'                画像を1枚判定
  check --rules FILE [--image PATH]  同じ入力を複数の条件で判定
  lint [--rules FILE] [FILE ...]    ファイルまたは標準入力の差分を検査
  qa [--baseline PATH] PATH        画面画像またはディレクトリを検査
  search [--images] ROOT '条件'    テキストや画像を意味で検索
  watch [--id 名前] [--menu] [--notify] [--ai] [--task 目的]
                                   codex exec --json を監視
  dictation                        標準入力の apple / cohere を比較
  mcp                              MCPサーバーをstdioで起動

共通オプション（コマンドの前）
  --json             結果をJSON Linesで出力
  --threshold 0.8    確信度の下限。0.5を超え1以下
  --timeout 15s      1回の通信期限。上限30s
  --max-calls 50     1プロセスで許す呼び出し数
  --usage            終了時に利用量を標準エラーへ出力
  --dry-run          送信せず予定件数を表示
  --input-json       ask / score / classify / check の入力をJSONとして渡す

入力と質問をOpenAIに送信します。watchは --ai を付けた場合のみ送信します。
lint / qa / search は --list で対象の確認ができます。
終了コード   0 肯定・該当あり・成功   1 否定・該当なし   2 不確か・エラー
`

type app struct {
	api                  *session
	in                   io.Reader
	out, errOut          io.Writer
	threshold            float64
	jsonMode, structured bool
}

func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	return run(ctx, args, in, out, errOut, nil)
}

func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, api decision.Evaluator) int {
	s := &session{api: api}
	a := &app{api: s, in: in, out: out, errOut: errOut}
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(out, help) }
	fs.BoolVar(&a.jsonMode, "json", false, "")
	fs.BoolVar(&a.structured, "input-json", false, "")
	fs.Float64Var(&a.threshold, "threshold", .8, "")
	fs.BoolVar(&s.dry, "dry-run", false, "")
	fs.IntVar(&s.max, "max-calls", 50, "")
	fs.DurationVar(&s.timeout, "timeout", 15*time.Second, "")
	usage := fs.Bool("usage", false, "")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	args = fs.Args()
	if len(args) == 0 || args[0] == "help" {
		fs.Usage()
		return 0
	}
	if !(a.threshold > .5 && a.threshold <= 1) || s.max < 1 || s.timeout <= 0 || s.timeout > 30*time.Second {
		return a.fail("threshold、max-calls、timeout の範囲を確認してください")
	}
	if s.dry || *usage {
		defer s.report(errOut)
	}
	if s.dry {
		a.out = io.Discard
	}
	mode, tail := args[0], args[1:]
	if s.dry && mode == "mcp" {
		return a.fail("mcp は --dry-run に対応しません")
	}
	code := a.execute(ctx, mode, tail)
	if s.dry && code == 1 {
		return 0
	}
	return code
}

func (a *app) fail(v any) int { fmt.Fprintln(a.errOut, "decide:", v); return 2 }

func (a *app) execute(ctx context.Context, mode string, args []string) int {
	switch mode {
	case "watch":
		return a.monitor(ctx, args)
	case "mcp":
		if len(args) != 0 {
			return a.fail("decide mcp")
		}
		if err := serve(ctx, a.api, a.threshold); err != nil {
			return a.fail(err)
		}
		return 0
	case "qa", "search", "lint", "files", "images":
		return scan.Run(ctx, mode, args, a.in, a.out, a.errOut, a.api, a.threshold, a.jsonMode)
	case "filter":
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return a.fail("decide filter '条件'")
		}
		return a.filter(ctx, args[0])
	case "dictation":
		if len(args) != 0 {
			return a.fail("decide dictation < pair.json")
		}
		return a.dictate(ctx)
	case "image":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return a.fail("decide image PATH '質問'")
		}
		return a.ask(ctx, []decision.Question{predicate("check", args[1])}, args[0], true)
	case "check":
		fs := flag.NewFlagSet("check", flag.ContinueOnError)
		fs.SetOutput(a.errOut)
		rules := fs.String("rules", "", "YAML file")
		img := fs.String("image", "", "image file")
		if err := fs.Parse(args); err != nil || *rules == "" || fs.NArg() != 0 {
			return a.fail("decide check --rules FILE [--image PATH]")
		}
		qs, err := scan.Rules(*rules)
		if err != nil {
			return a.fail(err)
		}
		return a.ask(ctx, qs, *img, *img != "")
	case "ask", "score", "classify":
	default:
		if len(args) > 0 {
			return a.fail("コマンドを確認してください。decide --help")
		}
		args = []string{mode}
		mode = "ask"
	}
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return a.fail("質問または選択肢を1つの引数で渡してください")
	}
	q := predicate("check", args[0])
	switch mode {
	case "score":
		q = score(args[0])
	case "classify":
		var err error
		q, err = classify("入力内容に最も適した選択肢を1つ選ぶ。", strings.Split(args[0], ","))
		if err != nil {
			return a.fail(err)
		}
	}
	return a.ask(ctx, []decision.Question{q}, "", false)
}

func predicate(name, s string) decision.Question {
	return decision.Question{Name: name, Type: "predicate", Instructions: s}
}

func score(s string) decision.Question {
	return decision.Question{Name: "score", Type: "score", Instructions: s, Levels: []string{"非常に低い", "低い", "中程度", "高い", "非常に高い"}}
}

func classify(instruction string, choices []string) (decision.Question, error) {
	seen := map[string]bool{}
	for i, x := range choices {
		v := strings.TrimSpace(x)
		if v == "" || seen[v] || len(choices) < 2 || len(choices) > 255 {
			return decision.Question{}, errors.New("異なる選択肢を2〜255件指定してください")
		}
		choices[i] = v
		seen[v] = true
	}
	return decision.Question{Name: "classify", Type: "choice", Instructions: instruction, Choices: choices}, nil
}

func readLimited(in io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(in, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max || len(b) == 0 {
		return nil, fmt.Errorf("入力は1〜%dバイトで指定してください", max)
	}
	return b, nil
}

func (a *app) ask(ctx context.Context, qs []decision.Question, path string, isImage bool) int {
	var input decision.Input
	if isImage {
		f, err := os.Open(path)
		if err != nil {
			return a.fail(err)
		}
		defer f.Close()
		b, err := readLimited(f, 8<<20)
		if err != nil {
			return a.fail(err)
		}
		input.Images = [][]byte{b}
	} else {
		b, err := readLimited(a.in, 256<<10)
		if err != nil {
			return a.fail(err)
		}
		if !utf8.Valid(b) || len(bytes.TrimSpace(b)) == 0 || bytes.IndexByte(b, 0) >= 0 {
			return a.fail("空でないUTF-8テキストを渡してください")
		}
		if a.structured {
			if !json.Valid(b) {
				return a.fail("JSONを読み取れません")
			}
			input.JSON = b
		} else {
			input.Text = string(b)
		}
	}
	r, err := a.api.Evaluate(ctx, input, qs)
	if err != nil {
		return a.fail(err)
	}
	code := 1
	for _, ans := range r.Answers {
		data, display, rc := format(ans, a.threshold)
		if a.jsonMode {
			if err := json.NewEncoder(a.out).Encode(data); err != nil {
				return a.fail(err)
			}
		} else {
			if len(qs) > 1 {
				fmt.Fprintf(a.out, "%s\t", ans.Name)
			}
			fmt.Fprintln(a.out, display)
		}
		if rc == 2 || code == 1 {
			code = rc
		}
	}
	return code
}

func format(ans decision.Answer, threshold float64) (map[string]any, string, int) {
	data := map[string]any{"type": ans.Type, "name": ans.Name, "verdict": "unknown"}
	switch ans.Type {
	case "predicate":
		data["probability"] = ans.Probability
		v := decision.Verdict(ans.Probability, threshold)
		data["verdict"] = v
		if v == "yes" {
			return data, v, 0
		}
		if v == "no" {
			return data, v, 1
		}
	case "choice":
		data["confidence"] = ans.Confidence
		data["probabilities"] = ans.Probabilities
		if ans.Confidence >= threshold {
			data["choice"] = ans.Choice
			data["verdict"] = "ok"
			return data, ans.Choice, 0
		}
	case "score":
		if ans.Score < 0 || ans.Score > 4 {
			return data, "unknown", 2
		}
		n := math.Round(ans.Score*2500) / 100
		data["score"] = n
		data["confidence"] = ans.Confidence
		data["verdict"] = "ok"
		return data, fmt.Sprintf("%g", n), 0
	}
	return data, "unknown", 2
}

func (a *app) filter(ctx context.Context, question string) int {
	s := bufio.NewScanner(a.in)
	s.Buffer(make([]byte, 4096), 256<<10)
	q := []decision.Question{predicate("match", question)}
	code := 1
	for row := 1; s.Scan(); row++ {
		line := s.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !utf8.ValidString(line) || strings.IndexByte(line, 0) >= 0 {
			return a.fail("UTF-8テキストを渡してください")
		}
		r, err := a.api.Evaluate(ctx, decision.Input{Text: line}, q)
		if err != nil {
			return a.fail(err)
		}
		ans := r.Answers[0]
		_, _, rc := format(ans, a.threshold)
		if rc == 2 {
			fmt.Fprintf(a.errOut, "行 %d: 判定を保留しました\n", row)
			code = 2
		}
		if rc != 0 {
			continue
		}
		if code != 2 {
			code = 0
		}
		if a.jsonMode {
			err = json.NewEncoder(a.out).Encode(map[string]any{"line": row, "text": line, "probability": ans.Probability})
		} else {
			_, err = fmt.Fprintln(a.out, line)
		}
		if err != nil {
			return a.fail(err)
		}
	}
	if s.Err() != nil {
		return a.fail(s.Err())
	}
	return code
}

func (a *app) dictate(ctx context.Context) int {
	b, err := readLimited(a.in, 64<<10)
	if err != nil {
		return a.fail(err)
	}
	var p dictation.Pair
	if !utf8.Valid(b) || json.Unmarshal(b, &p) != nil {
		return a.fail("apple と cohere を含むJSONが必要です")
	}
	sel, err := dictation.Choose(ctx, a.api, p, a.threshold)
	if err != nil {
		return a.fail(err)
	}
	if sel.Fallback {
		fmt.Fprintln(a.errOut, "判定を保留しCohere候補を維持しました:", sel.Reason)
	}
	if a.jsonMode {
		err = json.NewEncoder(a.out).Encode(sel)
	} else {
		_, err = fmt.Fprintln(a.out, sel.Text)
	}
	if err != nil {
		return a.fail(err)
	}
	return 0
}
