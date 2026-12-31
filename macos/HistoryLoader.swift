import Foundation
import Darwin

// The one-shot helper owns all parsing. Only redacted timelines and opened
// rounds are cached, in memory, independently of the migration plan.
enum HistoryLoader {
    private static let cache: NSCache<NSString, NSDictionary> = {
        let cache = NSCache<NSString, NSDictionary>()
        cache.countLimit = 96
        cache.totalCostLimit = 8 << 20
        return cache
    }()

    static func version(_ path: String) -> String? {
        var info = stat()
        guard lstat(path, &info) == 0, info.st_mode & S_IFMT == S_IFREG else { return nil }
        let timestamp = info.st_mtimespec
        return "\(timestamp.tv_sec * 1_000_000_000 + timestamp.tv_nsec)-\(info.st_size)"
    }

    static func read(_ query: Object) throws -> Object {
        let row = query["row"] as? Object ?? [:]
        let path = row.s("path")
        let before = version(path)
        let expected = query.s("historyVersion")
        let key = "\(row.s("src"))/\(query.number("start"))/\(query.number("end"))/\(before ?? "")/\(path)" as NSString
        if let before, expected.isEmpty || expected == before,
           let hit = cache.object(forKey: key) as? Object { return hit }
        let answer = try run(query, report: { _ in }) as? Object ?? [:]
        if let before, before == version(path), answer["error"] == nil, !answer.isEmpty,
           let bytes = try? JSONSerialization.data(withJSONObject: answer) {
            cache.setObject(answer as NSDictionary, forKey: key, cost: bytes.count)
        }
        return answer
    }

    private static let queue = DispatchQueue(label: "EasySession.history.detail", qos: .userInitiated)

    static func detail(_ query: Object) async -> Object {
        await withCheckedContinuation { continuation in
            queue.async {
                continuation.resume(returning: (try? read(query)) ?? ["error":"无法读取该轮"])
            }
        }
    }
}

extension Store {
    func loadHistory() {
        let source = ["src": row.s("src"), "path": row.s("path"), "id": row.s("id")]
        request(["op":"history","row":source]) { value in
            self.initialInput = ""
            guard let result = value as? Object else { return }
            if self.plan["items"] != nil,
               self.plan.s("version") != result.s("historyVersion").split(separator: "-").first.map(String.init) {
                self.error = "源已变化，请刷新"
                return
            }
            self.plan["timeline"] = result["timeline"]
            self.plan["unanchored"] = result["unanchored"]
            self.plan["historyVersion"] = result["historyVersion"]
            self.step = 0
        }
    }

    // Only an explicit migration needs the complete projection.
    // Keep the timeline's identity and any existing selections on return.
    func preparePlan(_ ready: @escaping () -> Void) {
        guard plan["historyVersion"] != nil else { ready(); return }
        let version = plan.s("historyVersion")
        guard HistoryLoader.version(row.s("path")) == version else {
            error = "源已变化，请刷新"
            return
        }
        if plan["items"] != nil { ready(); return }
        request(["op":"preview","row":row]) { value in
            guard var full = value as? Object, HistoryLoader.version(self.row.s("path")) == version else {
                self.error = "源已变化，请刷新"
                return
            }
            full["timeline"] = self.plan["timeline"]
            full["historyVersion"] = version
            self.plan = full
            self.desktop = full.yes("desktop")
            ready()
        }
    }
}
