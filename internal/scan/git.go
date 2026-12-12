package scan

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// gitFiles limits a recursive search to tracked and non-ignored files inside a working tree.
func gitFiles(root string) (map[string]bool, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, nil
		}
		dir = parent
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", root, "-c", "core.fsmonitor=false", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".")
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH"), "GIT_OPTIONAL_LOCKS=0"}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	failure := errors.New("Git の対象ファイルを確認できません。対象フォルダと git を確認してください")
	if err := cmd.Start(); err != nil {
		return nil, failure
	}
	const limit = 4 << 20
	output, err := io.ReadAll(io.LimitReader(stdout, limit+1))
	if len(output) > limit || err != nil {
		cancel()
	}
	if wait := cmd.Wait(); wait != nil || err != nil || len(output) > limit {
		return nil, failure
	}
	allow := make(map[string]bool)
	for _, name := range strings.Split(string(output), "\x00") {
		if name != "" {
			allow[filepath.Join(root, name)] = true
		}
	}
	return allow, nil
}
