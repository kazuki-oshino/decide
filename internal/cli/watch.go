package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/kazuki-oshino/decide/internal/watch"
)

var validID = regexp.MustCompile(`^[\p{L}\p{N}_.-]{1,64}$`)

func (a *app) monitor(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("watch", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	id := flags.String("id", fmt.Sprintf("job-%d", os.Getpid()), "ログに表示する実行名")
	ai := flags.Bool("ai", false, "最終報告と実行集計をOpenAIに送信")
	task := flags.String("task", "", "--ai で依頼とのずれを判定する目的")
	menu := flags.Bool("menu", false, "Macアプリに状態を表示")
	notify := flags.Bool("notify", false, "macOSの通知を利用")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || !validID.MatchString(*id) || *task != "" && !*ai {
		return a.fail("watch --id は64文字以内の英数字・日本語・_.-。--task は --ai と併用してください")
	}
	if (*notify || *menu) && runtime.GOOS != "darwin" {
		return a.fail("--notify と --menu はmacOS専用です")
	}
	opt := watch.Options{ID: *id, Task: *task, Threshold: a.threshold}
	if *ai {
		opt.API = a.api
	}
	var last string
	err := watch.Monitor(ctx, a.in, opt, func(e watch.Event) error {
		last = e.Status
		if a.api.dry {
			return nil
		}
		if a.jsonMode {
			if err := json.NewEncoder(a.out).Encode(e); err != nil {
				return err
			}
		} else {
			fmt.Fprintln(a.out, e)
		}
		if *menu {
			if err := appendStatus(e); err != nil {
				return err
			}
		}
		if *notify && e.Status != "running" {
			if err := sendNotice(ctx, e); err != nil {
				fmt.Fprintln(a.errOut, "macOSに通知を送れませんでした")
			}
		}
		return nil
	})
	if err != nil {
		return a.fail(err)
	}
	if last == "review" || last == "attention" {
		return 1
	}
	return 0
}

func appendStatus(e watch.Event) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "Library", "Application Support", "Decide")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "watch.jsonl")
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return errors.New("watch.jsonl は通常ファイルを指定してください")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(e)
}

func sendNotice(ctx context.Context, e watch.Event) error {
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// AppleScript source is constant. Values are passed as arguments only.
	cmd := exec.CommandContext(c, "/usr/bin/osascript", "-", "Decide • "+e.ID, e.Reason)
	cmd.Stdin = strings.NewReader("on run argv\n display notification (item 2 of argv) with title (item 1 of argv)\nend run")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	return cmd.Run()
}
