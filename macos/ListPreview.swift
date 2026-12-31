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
              result.number("turns") > 0 || result.yes("readOnly") else { return nil }
        let preview = ListPreview(source, result)
        cache.setObject(preview, forKey: key, cost: preview.full.utf8.count)
        return preview
    }
}

// Cancellation is scoped to this search helper, never to a migration.
final class SearchStop: @unchecked Sendable {
    private let lock = NSLock()
    private var process: Process?
    private var cancelled = false
    func attach(_ value:Process) {
        lock.lock(); defer { lock.unlock() }
        process=value
        if cancelled && value.isRunning {value.terminate()}
    }
    func stop(){
        lock.lock(); defer {lock.unlock()}
        cancelled=true
        if let process,process.isRunning {process.terminate()}
    }
}

struct SearchSnapshot: Equatable, Sendable {
    let scope:[String]
    let versions:[PreviewSource]
}
struct SearchResult: Sendable {
    let snapshot:SearchSnapshot
    var hits:[String:String]=[:]
    var skipped=0
}
actor ProjectSearch {
    static let shared=ProjectSearch()
    private var recent=[SearchResult]()
    func read(_ snapshot:SearchSnapshot,rows:[Object],stop:SearchStop) -> SearchResult {
        var answer=SearchResult(snapshot:snapshot)
        let valid={rows.allSatisfy{ HistoryLoader.version($0.s("path")) == $0.s("previewVersion") }}
        if let cached=recent.first(where:{$0.snapshot==snapshot}),valid(){return cached}
        guard !Task.isCancelled else{return answer}
        // Keep the Go bridge's exact-cwd boundary even for a repository search.
        let key=snapshot.scope[1]
        let allowed=rows.filter{$0.inProject(key)}
        for (cwd,part) in Dictionary(grouping:allowed,by:{$0.s("cwd")}) {
            if Task.isCancelled{return answer}
            let q:Object=["op":"projectSearch","scopeKey":key,"src":snapshot.scope[0],"cwd":cwd,"query":snapshot.scope[3],"rows":part]
            guard let response=try? run(q,search:stop,report:{_ in}) as? Object,
                  let hits=response["hits"] as? [String:String],!Task.isCancelled else{
                answer.skipped+=part.count
                continue
            }
            answer.hits.merge(hits){_,new in new}
            answer.skipped+=response.number("skipped")
        }
        if answer.skipped==0 && valid(){
            recent.insert(answer,at:0)
            if recent.count>4 {recent.removeLast()}
        }
        return answer
    }
}

// Flatten only the expanded part of a verified parent graph. Context parents
// around search hits are navigable but never part of the matching selection.
struct AgentTree {
    struct Node {
        let row:Object
        let level:Int
        let count:Int
        let open:Bool
        let context:Bool
    }
    var nodes=[Node]()
    init(scope:[Object],matches:[Object],query:Bool,expanded:Set<String>) {
        let matched=Set(matches.map{$0.s("uid")})
        var index=[String:Object]()
        for r in scope {index[r.s("uid")]=r}
        var include=matched
        if query {
            for r in matches {
                var parent=r.s("treeParent")
                while !parent.isEmpty,let next=index[parent],include.insert(parent).inserted{
                    parent=next.s("treeParent")
                }
            }
        }
        var children=[String:[Object]](), roots=[Object]()
        for r in scope where include.contains(r.s("uid")){
            let p=r.s("treeParent")
            if !p.isEmpty,include.contains(p),let parent=index[p],parent.number("agentDepth")+1==r.number("agentDepth"){
                children[p,default:[]].append(r)
            }else{roots.append(r)}
        }
        var pending=roots.reversed().map{($0,0)}
        while let (r,level)=pending.popLast(){
            let uid=r.s("uid"),kids=children[uid] ?? []
            let open=query || expanded.contains(uid)
            nodes.append(Node(row:r,level:level,count:kids.count,open:open,context: !matched.contains(uid)))
            if open {pending.append(contentsOf:kids.reversed().map{($0,level+1)})}
        }
    }
    var selectable:[Object] {nodes.compactMap{$0.context ? nil : $0.row}}
}
