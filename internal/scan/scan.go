package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/kazuki-oshino/decide/internal/decision"
	"go.yaml.in/yaml/v3"
)

type location struct {
	Path     string `json:"path"`
	Start    int    `json:"start,omitempty"`
	End      int    `json:"end,omitempty"`
	Baseline string `json:"baseline,omitempty"`
}

func (l location) String() string {
	if l.Start > 0 {
		return fmt.Sprintf("%s:%d-%d", l.Path, l.Start, l.End)
	}
	if l.Baseline != "" {
		return l.Path + "\t" + l.Baseline
	}
	return l.Path
}

type target struct {
	location
	input decision.Input
}

func predicate(name, question string) decision.Question {
	return decision.Question{Name: name, Type: "predicate", Instructions: question}
}

func Rules(path string) ([]decision.Question, error) {
	data, err := readFile(path, 64<<10)
	if err != nil {
		return nil, err
	}
	var config struct {
		Rules []struct{ Name, Question string }
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("%s: rules の YAML が不正です", path)
	}
	if decoder.Decode(new(yaml.Node)) != io.EOF || len(config.Rules) == 0 || len(config.Rules) > 400 {
		return nil, fmt.Errorf("%s: YAML 1文書にルールを1〜400件指定してください", path)
	}
	seen := map[string]bool{}
	var questions []decision.Question
	for i, r := range config.Rules {
		name, q := strings.TrimSpace(r.Name), strings.TrimSpace(r.Question)
		if name == "" || q == "" || seen[name] || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("%s: rules[%d] に一意の name と question が必要です", path, i)
		}
		seen[name] = true
		questions = append(questions, predicate(name, q))
	}
	return questions, nil
}

type plan struct {
	collection
	questions []decision.Question
	list      bool
}

func (p *plan) prepare(mode string, args []string, stdin io.Reader, errOut io.Writer) error {
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.Usage = func() {
		suffix := "パス 質問"
		switch mode {
		case "lint":
			suffix = "[ファイル ...]  (省略時は標準入力から git diff を受け取ります)"
		case "qa":
			suffix = "画像またはフォルダ"
		}
		fmt.Fprintf(errOut, "使い方  decide %s [オプション] %s\n", mode, suffix)
		flags.PrintDefaults()
	}
	flags.BoolVar(&p.list, "list", false, "送信せずに対象を表示")
	var rules, baseline string
	images := mode == "images" || mode == "qa"
	if mode == "search" {
		flags.BoolVar(&images, "images", false, "画像を検索")
	}
	if mode == "qa" {
		flags.StringVar(&baseline, "baseline", "", "比較元の画像またはフォルダ")
	}
	if mode == "qa" || mode == "lint" {
		flags.StringVar(&rules, "rules", "", "YAML ルールファイル")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	var empty string
	flags.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			empty = f.Name
		}
	})
	if empty != "" {
		return fmt.Errorf("--%s に空のパスは指定できません", empty)
	}
	paths := flags.Args()
	switch mode {
	case "search", "images", "files":
		if len(paths) != 2 || strings.TrimSpace(paths[1]) == "" {
			return errors.New("検索対象のパスと質問を指定してください")
		}
		p.questions = []decision.Question{predicate("match", paths[1])}
		paths = paths[:1]
	case "lint":
		p.questions = []decision.Question{
			predicate("debug", "削除し忘れたデバッグ出力や一時的な検証コードがありますか？"),
			predicate("ignored-error", "処理の失敗を無視したまま成功として扱う箇所がありますか？"),
		}
	case "qa":
		if len(paths) != 1 {
			return errors.New("検査する画像かフォルダを1つ指定してください")
		}
		p.questions = []decision.Question{
			predicate("clipping", "意図しない文字切れで内容を読めない箇所がありますか？"),
			predicate("overlap", "要素どうしの重なりで文字や操作ボタンが隠れていますか？"),
		}
		if baseline != "" {
			p.questions = append(p.questions, predicate("regression", "以前は読めた文字や操作できたボタンが今回の画像で見えなくなりましたか？"))
		}
	default:
		return errors.New("不明なコマンドです")
	}
	if baseline != "" {
		if err := checkPath(baseline); err != nil {
			return err
		}
	}
	if rules != "" {
		var err error
		p.questions, err = Rules(rules)
		if err != nil {
			return err
		}
	}
	if len(paths) == 0 {
		return p.diff(stdin)
	}
	for _, path := range paths {
		if err := p.files(path, images, baseline, mode != "lint", errOut); err != nil {
			return err
		}
	}
	if len(p.items) == 0 {
		return errors.New("対象ファイルがありません")
	}
	return nil
}

func Run(ctx context.Context, mode string, args []string, stdin io.Reader, out, errOut io.Writer, api decision.Evaluator, threshold float64, jsonMode bool) int {
	fail := func(err error) int { fmt.Fprintf(errOut, "%s: %v\n", mode, err); return 2 }
	var p plan
	if err := p.prepare(mode, args, stdin, errOut); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return fail(err)
	}
	if budget, ok := api.(interface{ CheckCalls(int) error }); ok && !p.list {
		if err := budget.CheckCalls(len(p.items)); err != nil {
			return fail(err)
		}
	}
	encode := json.NewEncoder(out).Encode
	status := 1
	for _, t := range p.items {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if p.list {
			if jsonMode {
				if err := encode(t.location); err != nil {
					return fail(err)
				}
			} else if _, err := fmt.Fprintln(out, t.location); err != nil {
				return fail(err)
			}
			status = 0
			continue
		}
		result, err := api.Evaluate(ctx, t.input, p.questions)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", t.location, err))
		}
		if len(result.Answers) != len(p.questions) {
			return fail(fmt.Errorf("%s: 回答数が一致しません", t.location))
		}
		for _, a := range result.Answers {
			verdict := decision.Verdict(a.Probability, threshold)
			if a.Type != "predicate" || verdict == "unknown" {
				fmt.Fprintf(errOut, "%s\t%s\t判定不能 (%s)\n", t.location, a.Name, a.Type)
				status = 2
				continue
			}
			if verdict == "no" {
				continue
			}
			if status == 1 {
				status = 0
			}
			if jsonMode {
				err = encode(struct {
					location
					Name        string  `json:"name"`
					Probability float64 `json:"probability"`
					Verdict     string  `json:"verdict"`
				}{t.location, a.Name, a.Probability, verdict})
			} else {
				_, err = fmt.Fprintf(out, "%s\t%s\t%.4f\n", t.location, a.Name, a.Probability)
			}
			if err != nil {
				return fail(err)
			}
		}
	}
	return status
}
