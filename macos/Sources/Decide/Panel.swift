import DecideCore
import SwiftUI

struct Panel: View {
    @Bindable var model: PanelModel
    let openImage: @MainActor () -> Void
    let capture: @MainActor () -> Void
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Label(model.image == nil ? "本文" : "画像", systemImage: model.image == nil ? "text.alignleft" : "photo")
                    .font(.headline)
                if model.image == nil {
                    Text("\(model.text.count) 文字").foregroundStyle(.secondary).monospacedDigit()
                }
                Spacer()
                Button("画像を開く…", systemImage: "folder", action: openImage)
                Button("範囲を撮影", systemImage: "viewfinder", action: capture)
                Button("クリア") {
                    model.clear()
                    focused = true
                }
            }
            preview
                .frame(minHeight: 140, maxHeight: .infinity)
                .background(.background, in: .rect(cornerRadius: 12))
                .overlay { RoundedRectangle(cornerRadius: 12).stroke(.quaternary) }
            Picker("チェック項目", selection: $model.preset) {
                ForEach(Preset.allCases, id: \.self) { Text($0.rawValue) }
            }
            .labelsHidden()
            .pickerStyle(.segmented)
            .controlSize(.large)

            VStack(alignment: .leading, spacing: 12) {
                if case .result = model.phase {
                    HStack {
                        Text("質問")
                        Spacer()
                        Text("判定")
                        Text("はいの確率").frame(width: 72, alignment: .trailing)
                    }
                    .font(.caption).foregroundStyle(.secondary)
                }
                ForEach(model.rules, id: \.name) { rule in
                    HStack(alignment: .firstTextBaseline) {
                        if model.preset == .custom {
                            TextField("はい・いいえで答えられる質問", text: $model.question, axis: .vertical)
                                .lineLimit(1...3)
                                .textFieldStyle(.roundedBorder)
                        } else {
                            Text(rule.question).fixedSize(horizontal: false, vertical: true)
                        }
                        Spacer(minLength: 8)
                        if case let .result(answers) = model.phase,
                           let answer = answers.first(where: { $0.name == rule.name }) {
                            ResultLabel(answer: answer)
                        }
                    }
                }
            }
            .padding(14)
            .background(.quinary, in: .rect(cornerRadius: 12))

            if case let .error(message) = model.phase {
                Text(message).foregroundStyle(.red).textSelection(.enabled).lineLimit(4).help(message)
            }
            Divider()
            HStack {
                Button("API キー", systemImage: "key") { model.settings = true }
                Spacer()
                if case .sending = model.phase {
                    ProgressView().controlSize(.small)
                    Text("判定中…")
                } else {
                    Text("表示中の内容と質問を OpenAI に送信します。")
                        .font(.callout).foregroundStyle(.secondary)
                }
                Button("送信して判定", action: model.send)
                    .keyboardShortcut(.return, modifiers: .command)
                    .controlSize(.large)
                    .buttonStyle(.borderedProminent)
                    .disabled(!model.canSend)
                    .help("送信して判定（⌘Return）")
            }
        }
        .padding(20)
        .frame(minWidth: 620, minHeight: 530)
        .disabled(model.busy)
        .sheet(isPresented: $model.settings) { CredentialSheet() }
    }

    @ViewBuilder private var preview: some View {
        if let data = model.image, let image = NSImage(data: data) {
            Image(nsImage: image).resizable().scaledToFit().padding(8)
                .frame(maxWidth: .infinity)
                .accessibilityLabel("送信する画像")
        } else {
            ZStack(alignment: .topLeading) {
                if model.text.isEmpty {
                    Text("ここにテキストを貼り付けるか、入力してください。")
                        .foregroundStyle(.tertiary).padding(.leading, 5)
                }
                TextEditor(text: $model.text)
                    .focused($focused)
                    .font(model.preset == .code ? .body.monospaced() : .body)
                    .scrollContentBackground(.hidden)
                    .autocorrectionDisabled()
                    .accessibilityLabel("送信する本文")
                    .onAppear { focused = true }
            }
            .padding(12)
        }
    }
}

private struct ResultLabel: View {
    let answer: Answer

    var body: some View {
        HStack(spacing: 6) {
            switch answer.verdict {
            case .yes: Label("はい", systemImage: "checkmark.circle.fill").foregroundStyle(.tint)
            case .no: Label("いいえ", systemImage: "minus.circle")
            case .unknown: Label("保留", systemImage: "questionmark.circle").foregroundStyle(.orange)
            case .refusal: Label("回答不可", systemImage: "nosign").foregroundStyle(.secondary)
            }
            Text(answer.probability?.formatted(.percent.precision(.fractionLength(0...1))) ?? "―")
                .monospacedDigit()
                .foregroundStyle(.secondary)
                .frame(width: 72, alignment: .trailing)
                .accessibilityLabel("はいの確率")
                .accessibilityValue(answer.probability?.formatted(.percent) ?? "なし")
        }
        .fixedSize()
    }
}

private struct CredentialSheet: View {
    @Environment(\.dismiss) private var dismiss
    @State private var key = ""
    @State private var note = ""
    @State private var confirming = false

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Label("OpenAI API キー", systemImage: "key.fill").font(.headline)
            if Credentials.environment != nil {
                Text("このアプリは環境変数の API キーを優先します。")
            }
            Text("保存すると、この Mac のキーチェーンにある Decide のキーを追加または更新します。")
                .foregroundStyle(.secondary)
            SecureField("API キー", text: $key)
                .textFieldStyle(.roundedBorder)
            if !note.isEmpty { Text(note) }
            HStack {
                Button("保存済みのキーを削除…", role: .destructive) { confirming = true }
                    .confirmationDialog("Decide の API キーを削除しますか？", isPresented: $confirming) {
                        Button("削除", role: .destructive) { change(save: false) }
                    }
                Spacer()
                Button("閉じる") { dismiss() }.keyboardShortcut(.cancelAction)
                Button("保存") { change(save: true) }
                    .disabled(key.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .keyboardShortcut(.defaultAction)
            }
        }
        .frame(width: 410)
        .padding(22)
    }

    private func change(save: Bool) {
        do {
            if save {
                try Credentials.save(key.trimmingCharacters(in: .whitespacesAndNewlines))
            } else {
                try Credentials.remove()
            }
            key = ""
            note = save ? "キーチェーンに保存しました。" : "キーを削除しました。"
        } catch {
            note = error.localizedDescription
        }
    }
}
