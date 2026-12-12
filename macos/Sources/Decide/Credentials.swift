import DecideCore
import Foundation
import Security

enum Credentials {
    private static var query: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "com.kazuki-oshino.Decide",
            kSecAttrAccount as String: "OPENAI_API",
        ]
    }

    static var environment: String? {
        ["OPENAI_API", "OPENAI_API_KEY"].compactMap {
            ProcessInfo.processInfo.environment[$0]?.trimmingCharacters(in: .whitespacesAndNewlines)
        }.first { !$0.isEmpty }
    }

    static func read() throws -> String {
        if let environment { return environment }
        var request = query
        request[kSecReturnData as String] = true
        var result: CFTypeRef?
        let code = SecItemCopyMatching(request as CFDictionary, &result)
        guard code != errSecItemNotFound else {
            throw Failure("「API キー」を開き、OpenAI のキーを設定してください。")
        }
        try check(code)
        guard let data = result as? Data, let key = String(data: data, encoding: .utf8), !key.isEmpty else {
            throw Failure("キーチェーンの API キーを保存し直してください。")
        }
        return key
    }

    static func save(_ key: String) throws {
        let value = [kSecValueData as String: Data(key.utf8)]
        let status = SecItemUpdate(query as CFDictionary, value as CFDictionary)
        if status == errSecItemNotFound {
            var entry = query
            entry[kSecValueData as String] = Data(key.utf8)
            entry[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
            try check(SecItemAdd(entry as CFDictionary, nil))
        } else {
            try check(status)
        }
    }

    static func remove() throws {
        let status = SecItemDelete(query as CFDictionary)
        if status != errSecItemNotFound { try check(status) }
    }

    private static func check(_ status: OSStatus) throws {
        guard status == errSecSuccess else {
            throw Failure("キーチェーンにアクセスできませんでした（\(status)）。")
        }
    }
}
