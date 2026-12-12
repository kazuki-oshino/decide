# Decide

[English](README.md) · [MIT ライセンス](LICENSE)

手元のテキスト、差分、画像に質問し、判定結果を CLI、Mac、MCP で使います。通信、判定基準、利用量の集計は Go の CLI にまとめました。Swift の Mac アプリも同じ実行ファイルを呼びます。

## AI エージェント用スキルをインストールする

[decide スキル](skills/decide/SKILL.md) は、依頼に合うコマンドの選択、送信範囲と呼び出し回数の見積もり、判定結果の確認に使えます。Go 1.25 以上と Node.js 22.20 以上を用意し、Codex で使う場合は次の 2 行を実行します。

```sh
go install github.com/kazuki-oshino/decide/cmd/decide@latest
npx skills add kazuki-oshino/decide --skill decide -a codex -g
```

1 行目が CLI 本体、2 行目がスキルです。`decide` を PATH から呼び出せる状態にしてください。`-g` を付けると `~/.agents/skills/decide/` に配置され、複数のプロジェクトで使えます。現在のプロジェクトだけに入れる場合は `-g` を外します。Claude Code では `codex` を `claude-code` に、Cursor では `cursor` に変更してください。[skills CLI の使い方](https://github.com/vercel-labs/skills)

スクリーンショットがあるプロジェクトで、次のように依頼できます。送信前の確認には API キーは不要です。

> $decide ./screenshots の画面検査で対象になる画像と、予定の API 呼び出し回数を確認して。ファイルは送信しないで。

実際に判定する場合は、エージェントが使う環境変数 `OPENAI_API` または `OPENAI_API_KEY` にキーを設定します。スキルにキーを書き込まないでください。グローバルのスキルは `npx skills update decide -g` で更新できます。[使用例](skills/decide/references/examples.md)

## まず 1 回判定する

Go 1.25 以上で、このリポジトリのルートから実行してください。

```sh
go build -o bin/decide ./cmd/decide
export PATH="$PWD/bin:$PATH"
printf '%s\n' 'すべてのテストに成功しました' | decide --usage 'テストは成功した？'
```

CLI は環境変数 `OPENAI_API` を優先し、空なら `OPENAI_API_KEY` を使います。キーはシェルの履歴、引数、リポジトリに書き込まないでください。判定には [OpenAI Decisions API](https://developers.openai.com/api/docs/guides/decisions) を使います。入力と質問は OpenAI に送られます。

### 送信前に確認する

```sh
decide search --list examples 'デバッグ出力を検出するルールか？'
decide --dry-run search examples 'デバッグ出力を検出するルールか？'
decide --max-calls 10 --usage search examples 'デバッグ出力を検出するルールか？'
```

- `--list` でパスと対象範囲を、`--dry-run` で予定回数・質問数・入力サイズを確認できます。どちらも API を呼びません。実行時にはファイルを読み直します。
- 1 プロセスの上限は 50 回です。`--max-calls` で変更できます。フォルダ検索と一括検査は超過が分かれば送信前に停止します。`filter` は逐次処理のため上限までの行を送信します。MCP は再起動で回数がリセットされます。
- `--usage` は呼び出し回数、質問数、応答で確認した入力トークンを標準エラーに出します。月額上限の管理や残高の取得は行いません。
- 入力に個人情報や秘密が含まれないか確認してください。特に貼り付けた文章、画像、標準入力の内容は自動で匿名化されません。

## 1. 文章の判定、分類、採点と行の抽出

```sh
printf '%s\n' '更新後に起動できません' | decide --json classify '不具合,要望,質問,その他'
printf '%s\n' '明日までに確認してください' | decide score '依頼の明確さ'
printf '%s\n' 'すべて成功' '接続に失敗' | decide filter '対処が必要なエラーか？'
printf '%s\n' '内容を確認してください' | decide --json check --rules examples/check.yml
printf '%s\n' '{"failed":2}' | decide --input-json ask '失敗が1件以上あるか？'
decide image home.png '主要な操作ボタンが見えるか？'
```

`ask` は省略できます。`classify` はカンマ区切りで異なる選択肢を 2〜255 件受け取ります。`score` は 5 段階の期待値を 0〜100 に換算します。`filter` は空行を除き 1 行ずつ判定し、該当行を入力順に出力します。`check` は [YAML](examples/check.yml) の全質問をまとめて 1 回で送信します。画像にも `check --rules FILE --image PATH` を使えます。

共通オプションはコマンドの前に置きます。`--json` は JSON Lines、`--input-json` はオブジェクトまたはオブジェクトの配列、`--timeout 3s` は 1 回の通信期限です。通常の期限は 15 秒、最大 30 秒です。

| 終了値 | 通常の判定 | lint・qa・search・filter |
| --- | --- | --- |
| 0 | yes、分類または採点成功 | 該当あり |
| 1 | no | 該当なし |
| 2 | 保留、拒否、エラー | 保留、拒否、エラー |

初期値は肯定確率 80% 以上で yes、20% 以下で no、中間は unknown です。`--threshold 0.9` で判定を厳しくできます。複数の質問では保留が 1 件でもあれば終了値 2、残りは yes が 1 件以上あれば 0 です。採点は確信度で除外しません。確率はモデルの見積もりです。

## 2. Codex の実行状況を監視する

```sh
decide watch --id demo < examples/watch.jsonl
codex exec --json 'テストの失敗原因を調べて' | decide watch --id tests --menu --notify
codex exec --json '変更の影響を調べて' | decide watch --ai --task '調査のみ'
```

[Codex のイベント](https://learn.chatgpt.com/docs/non-interactive-mode) を標準入力から読みます。サンプルの 1 行目はキー不要です。パイプは元のイベントを消費します。最終回答も残したい場合は Codex の `--output-last-message` で保存先を指定してください。

- 初期設定ではローカルで同じコマンドの連続失敗、変更後の検証漏れ、質問で終わる報告、ターンの失敗や中断を検出します。コマンド名を使った推定なので実際の検証範囲は確認してください。
- `--ai` は最終報告と実行件数の集計、任意の `--task` を送り、判断待ち、未解決、検証不足、依頼とのずれを調べます。最終報告に引用された情報も含まれます。
- Mac の `--notify` は通知、`--menu` は実行名、時刻、状態、定型の理由を `~/Library/Application Support/Decide/watch.jsonl` に追記します。メニューに直近 3 件を表示します。
- 最終状態が完了なら 0、要確認・判断待ちなら 1、失敗・中断・通信エラーなら 2 です。

## 3〜4. スクリーンショット QA と自然言語のルール検査

```sh
decide qa --baseline previous current
decide qa --rules examples/qa.yml screenshots
git diff --cached -- src | decide lint --list
git diff --cached -- src | decide lint --rules examples/lint.yml
```

スクリーンショットの文字切れや重なりを調べ、同名画像の新旧比較もできます。差分の検査では追加行だけを送ります。ルールは 1 入力につきまとめて判定します。`lint` と `qa` は指摘があると終了値 0 です。CI で使う場合はこの値を明示的に扱ってください。

## 5. 日本語の音声認識候補を選ぶ

```sh
printf '%s\n' '{"apple":"明日の会議を始めましょう","cohere":"明日の怪議を始めましょう"}' | decide --json dictation
```

CLI は渡された文字列を比較し、元の候補のいずれかを返します。数字列が異なる場合、判定に迷う場合、通信できない場合は Cohere の確定文を維持します。`fallback` と `reason` で判別できます。音声は扱いません。

## 6. 意味でファイル、コード、画像を探す

```sh
decide search src '購入情報の復元処理があるか？'
decide search --images screenshots '通信エラーの再試行ボタンがあるか？'
```

都度、対象のテキストを最大 80 行ずつ、画像を 1 枚ずつ判定します。永続インデックスは作りません。探索範囲、除外設定、上限、判定結果の読み方は [ファイル検索と検査](docs/scans.md) にまとめています。

## 7. Mac アプリで選択範囲や画像を判定する

macOS 26 以降で、ソースからのビルドには Swift 6.2 以上を使います。

```sh
just mac
./build/Decide.app/Contents/MacOS/Decide
```

`just run` でもビルドして起動できます。ウインドウを閉じてもメニューバーから呼び出せます。別のアプリで文章を選択して **⌃⌥⌘D** でプレビューし、**⌘Return** で送信します。画像ファイルや範囲撮影にも対応します。Finder から起動して環境変数が渡らない場合はアプリの「API キー」からキーチェーンを使えます。[権限と操作方法](macos/README.md)

## MCP から使う

`decide mcp` は標準入出力で `decide_ask`、`decide_classify`、`decide_score` を公開します。引数は `text` と `question`、分類ではさらに `choices` が必要です。ツールに渡した入力が OpenAI に送信されます。ファイル読み取りや任意コマンド実行の機能はありません。

[Codex の MCP 設定例](https://learn.chatgpt.com/docs/extend/mcp?surface=cli) に沿って使う場合、次のパスを手元の絶対パスに変更してください。環境変数名だけを設定し、キーそのものは保存しません。

```toml
[mcp_servers.decide]
command = "/absolute/path/to/decide/bin/decide"
args = ["mcp"]
env_vars = ["OPENAI_API"]
```

## 開発と検証

`just check` で Go の依存検証、静的チェック、競合検出付きテスト、Swift テスト、差分チェックを実行します。テストは有料 API を呼びません。CLI 単体なら `go test ./...` と `go build -o bin/decide ./cmd/decide` を使えます。CLI を更新したら Mac アプリも `just mac` で再ビルドしてください。
