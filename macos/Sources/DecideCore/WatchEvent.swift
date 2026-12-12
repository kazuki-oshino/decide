import Foundation

public struct WatchEvent: Decodable, Sendable {
    public enum Status: String, Decodable, Sendable {
        case running, complete, review, attention, failed, incomplete
    }

    public let timestamp: String
    public let id: String
    public let status: Status
    public let reason: String?

    public static func recent(at file: URL) throws -> [WatchEvent] {
        let handle = try FileHandle(forReadingFrom: file)
        defer { try? handle.close() }
        let size = try handle.seekToEnd()
        let limit: UInt64 = 64 * 1024
        try handle.seek(toOffset: size - min(size, limit))
        let data = try handle.read(upToCount: Int(limit)) ?? Data()
        let decoder = JSONDecoder()
        var events: [WatchEvent] = []
        for line in data.split(separator: 10).reversed() {
            guard let event = try? decoder.decode(WatchEvent.self, from: line),
                  !events.contains(where: { $0.id == event.id }) else { continue }
            events.append(event)
            if events.count == 3 { break }
        }
        return events
    }
}
