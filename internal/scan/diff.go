package scan

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var hunk = regexp.MustCompile(`^@@ -[0-9]+(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)

func count(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

func (c *collection) diff(r io.Reader) error {
	body, err := io.ReadAll(io.LimitReader(r, maxText+1))
	if err != nil {
		return err
	}
	if len(body) > maxText || !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return errors.New("UTF-8 の git diff を1 MiB以内で渡してください")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var path string
	var old, newLines, next, added int
	var block strings.Builder
	flush := func() error {
		if added == 0 {
			return nil
		}
		err := c.text(path, next-added, block.String())
		block.Reset()
		added = 0
		return err
	}
	seen := false
	invalid := errors.New("git diff の形式を確認してください。バイナリ差分には対応していません")
	for line := range strings.SplitSeq(strings.TrimSuffix(string(body), "\n"), "\n") {
		if strings.HasPrefix(line, "\\ ") {
			continue
		}
		if old > 0 || newLines > 0 {
			if strings.HasPrefix(line, "+") {
				if path == "/dev/null" || sensitiveText.MatchString(line[1:]) {
					return fmt.Errorf("%q: 追加行が不正か機密情報を含む可能性があります", path)
				}
				block.WriteString(line[1:])
				block.WriteByte('\n')
				added++
				next++
				newLines--
			} else {
				if err := flush(); err != nil {
					return err
				}
				switch {
				case strings.HasPrefix(line, " "):
					old--
					newLines--
					next++
				case strings.HasPrefix(line, "-"):
					old--
				default:
					return invalid
				}
			}
			if old < 0 || newLines < 0 {
				return invalid
			}
			continue
		}
		if err := flush(); err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(line, "diff --git "), strings.HasPrefix(line, "--- "):
			path = ""
		case strings.HasPrefix(line, "+++ "):
			path, _, _ = strings.Cut(line[4:], "\t")
			if strings.HasPrefix(path, "\"") {
				path, err = strconv.Unquote(path)
				if err != nil {
					return invalid
				}
			}
			path = strings.TrimPrefix(path, "b/")
			if path == "" || excluded(path) {
				return fmt.Errorf("%q: 差分に対象外のファイルがあります", path)
			}
		case strings.HasPrefix(line, "@@"):
			m := hunk.FindStringSubmatch(line)
			if m == nil || path == "" {
				return invalid
			}
			old, next, newLines = count(m[1]), count(m[2]), count(m[3])
			if old > maxText || next > 1<<31 || newLines > maxText || (next == 0 && newLines > 0) {
				return invalid
			}
			seen = true
		case strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "GIT binary patch"), strings.HasPrefix(line, "+"), strings.HasPrefix(line, "-"), strings.HasPrefix(line, " "):
			return invalid
		}
	}
	if !seen || old != 0 || newLines != 0 {
		return invalid
	}
	return flush()
}
