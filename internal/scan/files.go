package scan

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kazuki-oshino/decide/internal/decision"
)

const (
	maxText  = 1 << 20
	maxImage = 8 << 20
	maxLines = 80
)

var (
	sensitiveName = regexp.MustCompile(`(?i)^(?:secrets?|credentials?|id_(?:rsa|dsa|ecdsa|ed25519)|service[-_]?account|google-services|GoogleService-Info)(?:[._-].*)?$|\.(?:key|p12|pem|p8|pfx|jks|mobileprovision|env)$`)
	sensitiveText = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|gh[pousr]_|github_pat_|AKIA|xox[baprs]-)[a-z0-9_-]{12,}|\b(?:api[_-]?key|openai_api(?:_key)?|password|secret|token|authorization)["']?\s*[:=]\s*["']?[^\s"']{6,}`)
	excludedDir   = regexp.MustCompile(`(?i)^(?:node_modules|vendor|build|dist|target|cache|caches|__pycache__|deriveddata|pods|venv)$`)
	imageName     = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp)$`)
)

type collection struct {
	items []target
	size  int
}

func (c *collection) add(t target) error {
	c.size += len(t.input.Text)
	for _, img := range t.input.Images {
		c.size += len(img)
	}
	if len(c.items) >= 128 || c.size > 32<<20 {
		return errors.New("対象が128件または32 MiBを超えました。範囲を絞ってください")
	}
	c.items = append(c.items, t)
	return nil
}

func (c *collection) text(path string, start int, body string) error {
	for body != "" {
		rest := body
		end := start - 1
		for rest != "" && end-start+1 < maxLines {
			_, rest, _ = strings.Cut(rest, "\n")
			end++
		}
		part := body[:len(body)-len(rest)]
		if strings.TrimSpace(part) != "" {
			if err := c.add(target{location{Path: path, Start: start, End: end}, decision.Input{Text: part}}); err != nil {
				return err
			}
		}
		start, body = end+1, rest
	}
	return nil
}

func excluded(path string) bool {
	if strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return true
	}
	for _, s := range strings.Split(filepath.ToSlash(filepath.Clean(path)), "/") {
		if (strings.HasPrefix(s, ".") && s != "." && s != "..") || sensitiveName.MatchString(s) || excludedDir.MatchString(s) {
			return true
		}
	}
	return false
}

func checkPath(path string) error {
	if path == "" || strings.Contains(filepath.ToSlash(path)+"/", "/../") || excluded(path) {
		return fmt.Errorf("%q: 対象外のパスです", path)
	}
	for p := filepath.Clean(path); p != "." && p != filepath.Dir(p); p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if link, _ := os.Readlink(p); (p == "/var" || p == "/tmp") && (link == "private"+p || link == "/private"+p) {
				continue
			}
			return fmt.Errorf("%q: シンボリックリンクは対象外です", p)
		}
	}
	return nil
}

func readFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%q: 通常ファイル以外またはサイズ上限超過です", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, now) {
		return nil, fmt.Errorf("%q: 読み込み前にファイルが変わりました", path)
	}
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%q: サイズ上限超過です", path)
	}
	return body, err
}

func picture(path string) ([]byte, error) {
	if !imageName.MatchString(path) {
		return nil, fmt.Errorf("%q: 未対応の画像形式です", path)
	}
	body, err := readFile(path, maxImage)
	if err != nil {
		return nil, err
	}
	switch http.DetectContentType(body) {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return body, nil
	}
	return nil, fmt.Errorf("%q: 画像を確認できません", path)
}

func (c *collection) files(root string, images bool, baseline string, recurse bool, diag io.Writer) error {
	if err := checkPath(root); err != nil {
		return err
	}
	root = filepath.Clean(root)
	var allow map[string]bool
	if info, err := os.Stat(root); err != nil {
		return err
	} else if info.IsDir() && recurse {
		allow, err = gitFiles(root)
		if err != nil {
			return err
		}
	}
	var count int
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 4096 {
			return errors.New("探索範囲が4096項目を超えました")
		}
		if excluded(d.Name()) || (!d.IsDir() && (!d.Type().IsRegular() || imageName.MatchString(path) != images)) {
			if path == root {
				return fmt.Errorf("%q: 対象外のファイル形式です", path)
			}
			fmt.Fprintf(diag, "除外 %q\n", path)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != root {
				if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
					fmt.Fprintf(diag, "除外 %q (別のリポジトリ)\n", path)
					return filepath.SkipDir
				} else if !os.IsNotExist(err) {
					return err
				}
			}
			if !recurse {
				return fmt.Errorf("%q: lint にはファイルを指定してください", path)
			}
			return nil
		}
		if allow != nil && !allow[path] {
			fmt.Fprintf(diag, "除外 %q (Git の対象外)\n", path)
			return nil
		}
		if !images {
			body, err := readFile(path, maxText)
			if err != nil {
				return err
			}
			if !utf8.Valid(body) || bytes.IndexFunc(body, func(r rune) bool { return r < 32 && !strings.ContainsRune("\n\r\t\f", r) }) >= 0 || sensitiveText.Match(body) || len(bytes.TrimSpace(body)) == 0 {
				if path == root {
					return fmt.Errorf("%q: 空、バイナリまたは機密情報の可能性があります", path)
				}
				fmt.Fprintf(diag, "除外 %q (空、バイナリまたは機密情報の可能性)\n", path)
				return nil
			}
			return c.text(path, 1, string(body))
		}
		current, err := picture(path)
		if err != nil {
			return err
		}
		t := target{location{Path: path}, decision.Input{Images: [][]byte{current}}}
		if baseline != "" {
			old := baseline
			if path != root {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				old = filepath.Join(baseline, rel)
			}
			if err := checkPath(old); err != nil {
				return err
			}
			reference, err := picture(old)
			if err != nil {
				return err
			}
			t.Baseline = old
			t.input = decision.Input{Text: "1枚目は比較元、2枚目は検査対象です。2枚目について判定してください。", Images: [][]byte{reference, current}}
		}
		return c.add(t)
	})
}
