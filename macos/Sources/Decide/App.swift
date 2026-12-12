import Carbon
import DecideCore
import SwiftUI

@main @MainActor final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let model = PanelModel()
    private let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private var shortcut: EventHotKeyRef?
    private lazy var window: NSWindow = {
        let panel = Panel(model: model, openImage: openImage, capture: capture)
        let window = NSWindow(contentViewController: NSHostingController(rootView: panel))
        window.styleMask = [.titled, .closable, .resizable, .miniaturizable]
        window.title = "Decide"
        window.setContentSize(NSSize(width: 660, height: 560))
        window.isReleasedWhenClosed = false
        window.collectionBehavior = .moveToActiveSpace
        window.center()
        return window
    }()

    static func main() {
        let app = NSApplication.shared
        let delegate = AppDelegate()
        app.delegate = delegate
        app.setActivationPolicy(.accessory)
        withExtendedLifetime(delegate) { app.run() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        item.button?.image = NSImage(systemSymbolName: "checkmark.diamond", accessibilityDescription: "Decide")
        item.button?.toolTip = "Decide"
        let menu = NSMenu()
        menu.delegate = self
        item.menu = menu
        installEditMenu()
        installShortcut()
        if !CommandLine.arguments.contains("--background") { show() }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !flag && !model.busy { show() }
        return true
    }

    private func installShortcut() {
        var type = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        let status = InstallEventHandler(GetApplicationEventTarget(), { _, _, _ in
            MainActor.assumeIsolated { (NSApp.delegate as? AppDelegate)?.useSelection() }
            return noErr
        }, 1, &type, nil, nil)
        guard status == noErr else { return }
        let id = EventHotKeyID(signature: 0x44454349, id: 1)
        RegisterEventHotKey(UInt32(kVK_ANSI_D), UInt32(controlKey | optionKey | cmdKey),
                            id, GetApplicationEventTarget(), 0, &shortcut)
    }

    private func installEditMenu() {
        let menu = NSMenu()
        let app = NSMenu()
        app.addItem(withTitle: "閉じる", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        app.addItem(withTitle: "Decide を終了", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        menu.addItem(withTitle: "", action: nil, keyEquivalent: "").submenu = app
        let edit = NSMenu(title: "編集")
        edit.addItem(withTitle: "取り消す", action: Selector(("undo:")), keyEquivalent: "z")
        edit.addItem(withTitle: "やり直す", action: Selector(("redo:")), keyEquivalent: "Z")
        edit.addItem(.separator())
        edit.addItem(withTitle: "カット", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "コピー", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "ペースト", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "すべて選択", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        menu.addItem(withTitle: "", action: nil, keyEquivalent: "").submenu = edit
        NSApp.mainMenu = menu
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        menu.autoenablesItems = false
        func add(_ label: String, _ symbol: String, _ action: Selector?, enabled: Bool = true) {
            let entry = menu.addItem(withTitle: label, action: action, keyEquivalent: "")
            entry.target = self
            entry.image = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)
            entry.isEnabled = action != nil && enabled
        }

        let available = !model.busy && !model.settings
        let hint = shortcut == nil ? "（キー登録不可）" : "　⌃⌥⌘D"
        add("選択したテキストを使う" + hint, "character.cursor.ibeam", #selector(useSelection), enabled: available)
        add("判定画面を開く", "text.cursor", #selector(show))
        add("画像を開く…", "folder", #selector(openImage), enabled: available)
        add("範囲を撮影…", "viewfinder", #selector(capture), enabled: available)
        let file = URL.applicationSupportDirectory.appending(path: "Decide/watch.jsonl")
        if let events = try? WatchEvent.recent(at: file), !events.isEmpty {
            menu.addItem(.separator())
            menu.addItem(.sectionHeader(title: "Codex の実行状況"))
            for event in events {
                let date = try? Date(event.timestamp, strategy: .iso8601)
                let time = date?.formatted(date: .abbreviated, time: .shortened) ?? event.timestamp
                add("\(event.status.title)　\(event.id.prefix(32))　\(time)", "terminal", nil)
                menu.items.last?.toolTip = event.reason
            }
        }
        menu.addItem(.separator())
        add("API キー…", "key", #selector(settings), enabled: available)
        add("Decide を終了", "power", #selector(quit), enabled: !model.busy)
    }

    @objc private func show() {
        NSApp.activate()
        window.makeKeyAndOrderFront(nil)
    }

    @objc private func useSelection() {
        guard !model.busy, !model.settings else { return }
        do {
            model.replace(with: .text(try Capture.selection()))
        } catch {
            model.phase = .error(error.localizedDescription)
        }
        show()
    }

    @objc private func openImage() {
        let picker = NSOpenPanel()
        picker.allowedContentTypes = [.png, .jpeg]
        NSApp.activate()
        guard picker.runModal() == .OK, let file = picker.url else { return }
        do {
            model.replace(with: .image(try Capture.png(Data(contentsOf: file))))
        } catch {
            model.phase = .error(error.localizedDescription)
        }
        show()
    }

    @objc private func capture() {
        window.orderOut(nil)
        model.phase = .capturing
        Task {
            do {
                let data = try await Task.detached(priority: .userInitiated) {
                    try Capture.png(Capture.screenshot())
                }.value
                model.replace(with: .image(data))
            } catch {
                model.phase = .error(error.localizedDescription)
            }
            show()
        }
    }

    @objc private func settings() {
        show()
        model.settings = true
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        model.busy ? .terminateCancel : .terminateNow
    }

    @objc private func quit() {
        NSApp.terminate(nil)
    }
}

private extension WatchEvent.Status {
    var title: String {
        switch self {
        case .running: "実行中"
        case .attention: "要対応"
        case .complete: "完了"
        case .failed: "失敗"
        case .review: "要確認"
        case .incomplete: "未完了"
        }
    }
}
