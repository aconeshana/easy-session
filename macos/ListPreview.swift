import Foundation

struct PreviewSource: Hashable, Sendable {
    let harness: String
    let path: String
    let version: String

    init(_ row: Object) {
        harness = row.s("src")
        path = row.s("path")
        version = row.s("previewVersion")
    }
}

final class ListPreview: Sendable {
    let source: PreviewSource
    let turns: Int
    let full: String
    let subtitle: String

    init(_ source: PreviewSource, _ result: Object) {
        self.source = source
        turns = result.number("turns")
        full = result.s("lastInput")
        let line = full.prefix(512).split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
        subtitle = line + (full.dropFirst(512).isEmpty ? "" : "…")
    }
}

// Serialize one-shot helper reads off the main actor. Scrolling cancels
// queued work, and prompts never enter preferences or the migration row.
actor ListPreviewCache {
    static let shared = ListPreviewCache()
    private let cache = NSCache<NSString, ListPreview>()

    init() {
        cache.countLimit = 256
        cache.totalCostLimit = 8 * 1024 * 1024
    }

    func read(_ source: PreviewSource) -> ListPreview? {
        guard !Task.isCancelled, !source.version.isEmpty else { return nil }
        let key = source.path as NSString
        if let hit = cache.object(forKey: key), hit.source == source { return hit }
        let row = ["src": source.harness, "path": source.path, "previewVersion": source.version]
        guard let result = try? run(["op": "listPreview", "row": row], report: { _ in }) as? Object,
              result.number("turns") > 0 else { return nil }
        let preview = ListPreview(source, result)
        cache.setObject(preview, forKey: key, cost: preview.full.utf8.count)
        return preview
    }
}
