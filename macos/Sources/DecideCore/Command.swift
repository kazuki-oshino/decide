import Foundation

public enum Input: Sendable {
    case text(String)
    case image(Data)
}

public struct Rule: Encodable, Sendable {
    public let name: String
    public let question: String

    public init(_ name: String, _ question: String) {
        self.name = name
        self.question = question
    }
}

public enum Verdict: String, Decodable, Sendable {
    case yes, no, unknown, refusal
}

public struct Answer: Sendable {
    public let name: String
    public let verdict: Verdict
    public let probability: Double?
}

private struct Row: Decodable {
    let type: String
    let name: String
    let verdict: Verdict?
    let probability: Double?
}

public struct Failure: LocalizedError {
    public let errorDescription: String?

    public init(_ message: String) {
        errorDescription = message
    }
}

public func withPrivateDirectory<T>(_ body: (URL) throws -> T) throws -> T {
    let manager = FileManager.default
    let dir = manager.temporaryDirectory.appending(path: "Decide-" + UUID().uuidString)
    try manager.createDirectory(at: dir, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
    defer { try? manager.removeItem(at: dir) }
    return try body(dir)
}

public struct Command: Sendable {
    let executable: URL

    public init(executable: URL) {
        self.executable = executable
    }

    public func run(_ input: Input, rules: [Rule], key: String) throws -> [Answer] {
        try withPrivateDirectory { dir in
            let config = dir.appending(path: "rules.yml")
            try JSONEncoder().encode(["rules": rules]).write(to: config)
            let process = Process()
            process.executableURL = executable
            process.environment = ["OPENAI_API": key]
            var arguments = ["--json", "check", "--rules", config.path]
            let content = dir.appending(path: "input")
            switch input {
            case .text(let text):
                try Data(text.utf8).write(to: content)
                process.standardInput = try FileHandle(forReadingFrom: content)
            case .image(let data):
                let image = content.appendingPathExtension("png")
                try data.write(to: image)
                arguments += ["--image", image.path]
                process.standardInput = FileHandle.nullDevice
            }
            process.arguments = arguments
            let stdout = dir.appending(path: "results")
            let stderr = dir.appending(path: "errors")
            try Data().write(to: stdout)
            try Data().write(to: stderr)
            process.standardOutput = try FileHandle(forWritingTo: stdout)
            process.standardError = try FileHandle(forWritingTo: stderr)
            try process.run()
            process.waitUntilExit()

            let detail = try String(contentsOf: stderr, encoding: .utf8)
                .replacingOccurrences(of: key, with: "••••")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            guard process.terminationReason == .exit, (0...2).contains(process.terminationStatus),
                  detail.isEmpty else {
                throw Failure(detail.isEmpty ? "decide が途中で終了しました。" : String(detail.prefix(500)))
            }
            return try parse(Data(contentsOf: stdout), rules: rules)
        }
    }

    private func parse(_ data: Data, rules: [Rule]) throws -> [Answer] {
        let lines = data.split(separator: 10)
        let invalid = Failure("判定結果を読み取れません。decide の出力を確認してください。")
        guard lines.count == rules.count else { throw invalid }
        let decoder = JSONDecoder()
        let rows = try lines.map { line in
            guard let row = try? decoder.decode(Row.self, from: line) else { throw invalid }
            return row
        }
        return try rules.map { rule in
            guard let row = rows.first(where: { $0.name == rule.name }) else { throw invalid }
            if row.type == "refusal" {
                return Answer(name: row.name, verdict: .refusal, probability: nil)
            }
            guard row.type == "predicate", let verdict = row.verdict, verdict != .refusal,
                  let p = row.probability, (0...1).contains(p) else { throw invalid }
            return Answer(name: row.name, verdict: verdict, probability: p)
        }
    }
}
