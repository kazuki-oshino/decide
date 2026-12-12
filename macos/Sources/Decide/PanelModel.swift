import Foundation
import DecideCore
import Observation

enum Preset: String, CaseIterable {
    case custom = "自由質問"
    case writing = "文章"
    case code = "コード"
    case english = "英語"
    case screenshot = "画面"

    func rules(question: String) -> [Rule] {
        switch self {
        case .custom:
            [Rule("check", question)]
        case .writing:
            [Rule("typo", "誤字や脱字がありますか？"),
             Rule("tone", "相手を責めているように読める表現がありますか？"),
             Rule("ambiguity", "指示や依頼の内容に、複数の解釈ができる箇所がありますか？")]
        case .code:
            [Rule("bug", "想定される入力で誤った結果を返すバグがありますか？"),
             Rule("edge", "空の入力や境界値で例外やクラッシュが起きますか？"),
             Rule("secret", "認証情報や秘密鍵が直接書かれていますか？")]
        case .english:
            [Rule("grammar", "英文に文法やスペルの誤りがありますか？"),
             Rule("natural", "直訳調で不自然な英語表現がありますか？"),
             Rule("tone", "仕事の相手に送るには失礼な表現がありますか？")]
        case .screenshot:
            [Rule("clipping", "文字や操作ボタンが意図せず見切れていますか？"),
             Rule("overlap", "要素が重なって読めない箇所がありますか？"),
             Rule("locale", "翻訳漏れと思われる言語の混在や未置換の変数がありますか？")]
        }
    }
}

@MainActor @Observable final class PanelModel {
    enum Phase {
        case draft, capturing, sending, result([Answer]), error(String)
    }

    var phase = Phase.draft
    var text = "" { didSet { phase = .draft } }
    private(set) var image: Data?
    var preset = Preset.writing { didSet { phase = .draft } }
    var question = "" { didSet { phase = .draft } }
    var settings = false

    var rules: [Rule] { preset.rules(question: question) }
    var busy: Bool {
        switch phase {
        case .capturing, .sending: true
        default: false
        }
    }
    var canSend: Bool {
        !busy && (image != nil || !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            && (preset != .custom || !question.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
    }

    func clear() {
        replace(with: .text(""))
        question = ""
    }

    func replace(with input: Input) {
        switch input {
        case .image(let png):
            image = png
            text = ""
            preset = .screenshot
        case .text(let selection):
            image = nil
            text = selection
            if preset == .screenshot { preset = .writing }
        }
    }

    func send() {
        guard canSend else { return }
        let input = image.map(Input.image) ?? .text(text)
        let rules = rules
        let executable = Bundle.main.bundleURL.appending(path: "Contents/Helpers/decide")
        phase = .sending
        Task {
            do {
                let answers = try await Task.detached(priority: .userInitiated) {
                    try Command(executable: executable).run(input, rules: rules, key: Credentials.read())
                }.value
                phase = .result(answers)
            } catch {
                phase = .error(error.localizedDescription)
            }
        }
    }
}
