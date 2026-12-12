default:
    @just --list

# CLI をビルド
build:
    go build -trimpath -ldflags="-s -w" -o bin/decide ./cmd/decide

# CLI を同梱した Mac アプリを作成
mac: build
    macos/build.sh ./bin/decide ./build/Decide.app

# 環境変数を引き継いで起動
run: mac
    ./build/Decide.app/Contents/MacOS/Decide

# 外部 API を使わずに検証
check:
    go mod verify
    go vet ./...
    go test -race ./...
    swift test --package-path macos
    git diff --check
