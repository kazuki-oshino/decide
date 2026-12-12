import AppKit
import ApplicationServices
import DecideCore

enum Capture {
    static func selection() throws -> String {
        let options = ["AXTrustedCheckOptionPrompt": true] as CFDictionary
        guard AXIsProcessTrustedWithOptions(options) else {
            throw Failure("システム設定の「プライバシーとセキュリティ」→「アクセシビリティ」で Decide を許可するか、本文を貼り付けてください。")
        }
        let system = AXUIElementCreateSystemWide()
        AXUIElementSetMessagingTimeout(system, 0.5)
        var focused: CFTypeRef?
        var selected: CFTypeRef?
        guard AXUIElementCopyAttributeValue(system, kAXFocusedUIElementAttribute as CFString, &focused) == .success,
              let focused, CFGetTypeID(focused) == AXUIElementGetTypeID(),
              AXUIElementCopyAttributeValue(focused as! AXUIElement, kAXSelectedTextAttribute as CFString, &selected) == .success,
              let text = selected as? String, !text.isEmpty else {
            throw Failure("選択範囲を読み取れません。元のアプリでコピーして、本文に貼り付けてください。")
        }
        return text
    }

    static func screenshot() throws -> Data {
        try withPrivateDirectory { dir in
            let file = dir.appending(path: "capture.png")
            let capture = Process()
            capture.executableURL = URL(filePath: "/usr/sbin/screencapture")
            capture.arguments = ["-i", "-x", "-t", "png", file.path]
            capture.environment = [:]
            try capture.run()
            capture.waitUntilExit()
            guard capture.terminationStatus == 0, FileManager.default.fileExists(atPath: file.path) else {
                throw Failure("撮影を中止しました。撮影できない場合はシステム設定で画面収録を許可するか、画像ファイルを選んでください。")
            }
            return try Data(contentsOf: file)
        }
    }

    static func png(_ data: Data) throws -> Data {
        guard let bitmap = NSBitmapImageRep(data: data),
              let png = bitmap.representation(using: .png, properties: [:]) else {
            throw Failure("画像を開けません。PNG または JPEG を選んでください。")
        }
        return png
    }
}
