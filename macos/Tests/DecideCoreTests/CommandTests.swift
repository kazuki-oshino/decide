import DecideCore
import Foundation
import Testing

private func withCLI(_ script: String, test: (Command) throws -> Void) throws {
    let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: dir) }
    let file = dir.appending(path: "decide mock")
    try ("#!/bin/sh\nset -eu\n" + script).write(to: file, atomically: true, encoding: .utf8)
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: file.path)
    try test(Command(executable: file))
}

@Test func textAndRulesShareOneInvocation() throws {
    try withCLI(#"""
        test "$#" = 4
        test "$1 $2 $3" = "--json check --rules"
        test "$OPENAI_API" = 'fixture'
        test "$(cat)" = '選択範囲 $USER'
        test "$(stat -f %Lp "$(dirname "$4")")" = 700
        grep -Fq '引用\"と\n改行' "$4"
        echo '{"type":"predicate","name":"b","verdict":"unknown","probability":0.55}'
        echo '{"type":"predicate","name":"a","verdict":"yes","probability":0.95}'
        exit 2
        """#) { command in
        let results = try command.run(
            .text("選択範囲 $USER"), rules: [Rule("a", "引用\"と\n改行"), Rule("b", "質問")], key: "fixture")
        #expect(results.map(\.verdict) == [.yes, .unknown])
        #expect(results.map(\.probability) == [0.95, 0.55])
    }
}

@Test func imageUsesOnlyPreviewBytes() throws {
    try withCLI(#"""
        test "$#" = 6
        test "$5" = '--image'
        test "$(cat "$6")" = 'snapshot'
        test -z "$(cat)"
        echo '{"type":"predicate","name":"a","verdict":"no","probability":0.1}'
        exit 1
        """#) { command in
        let results = try command.run(.image(Data("snapshot".utf8)), rules: [Rule("a", "質問")], key: "fixture")
        #expect(results.map(\.verdict) == [.no])
    }
}

@Test(arguments: [
    "echo failure >&2; exit 2",
    "echo invalid",
    #"echo '{"type":"predicate","name":"wrong","verdict":"yes","probability":1}'"#,
    #"echo '{"type":"predicate","name":"a","verdict":"yes","probability":2}'"#,
])
func invalidResponsesAreErrors(script: String) throws {
    try withCLI(script) { command in
        #expect(throws: (any Error).self) {
            try command.run(.text("abc"), rules: [Rule("a", "質問")], key: "fixture")
        }
    }
}

@Test func refusesOnlyOneQuestion() throws {
    try withCLI(#"""
        echo '{"type":"refusal","name":"a"}'
        echo '{"type":"predicate","name":"b","verdict":"yes","probability":1}'
        exit 2
        """#) { command in
        let results = try command.run(.text("X"), rules: [Rule("a", "A"), Rule("b", "B")], key: "fixture")
        #expect(results.map(\.verdict) == [.refusal, .yes])
        #expect(results.first?.probability == nil)
    }
}

@Test func redactsCredentialFromDiagnostic() throws {
    try withCLI(#"""
        echo "test error: $OPENAI_API" >&2
        exit 2
        """#) { command in
        do {
            _ = try command.run(.text("abc"), rules: [Rule("a", "質問")], key: "fixture")
            Issue.record("エラーが表示されませんでした")
        } catch {
            #expect(error.localizedDescription.contains("test error"))
            #expect(!error.localizedDescription.contains("fixture"))
        }
    }
}

@Test func latestStatusPerRunSkipsPartialAndUnknownEvents() throws {
    try withPrivateDirectory { dir in
        let file = dir.appending(path: "watch.jsonl")
        let lines = #"""
            {"timestamp":"2026-12-12T10:00:00Z","id":"alpha","status":"running","reason":"started"}
            {"timestamp":"2026-12-12T10:01:00Z","id":"beta","status":"attention","reason":"waiting"}
            {"timestamp":"2026-12-12T10:02:00Z","id":"alpha","status":"complete","reason":"done"}
            {"timestamp":"2026-12-12T10:03:00Z","id":"gamma","status":"invalid"}
            {"time
            """#
        try lines.write(to: file, atomically: true, encoding: .utf8)
        let events = try WatchEvent.recent(at: file)
        #expect(events.map(\.id) == ["alpha", "beta"])
        #expect(events.map(\.status) == [.complete, .attention])
    }
}
