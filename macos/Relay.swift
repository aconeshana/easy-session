import SwiftUI
import AppKit

typealias Object = [String:Any]
extension Dictionary where Key == String, Value == Any {
    func s(_ key:String)->String { self[key] as? String ?? "" }
    func number(_ key:String)->Int { self[key] as? Int ?? 0 }
}
func run(_ input:Object,search:SearchStop?=nil,report:@escaping(String)->Void) throws -> Any {
    let p=Process(), stdin=Pipe(), stdout=Pipe()
    p.executableURL=Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/easysession")
    p.standardInput=stdin
    p.standardOutput=stdout
    p.standardError=FileHandle.nullDevice
    var env=ProcessInfo.processInfo.environment
    env["PATH"]=NSHomeDirectory()+"/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin"
    if CommandLine.arguments.contains("--smoke"), let home=env["EASYSESSION_TEST_HOME"] {
        env["HOME"]=home
    }
    p.environment=env
    try p.run()
    try stdin.fileHandleForWriting.write(contentsOf:JSONSerialization.data(withJSONObject:input))
    try stdin.fileHandleForWriting.close()
    search?.attach(p)
    var data=Data(),buffer=Data()
    while true {
        let chunk=stdout.fileHandleForReading.availableData
        if chunk.isEmpty {break}
        var start=buffer.endIndex
        buffer.append(chunk)
        while let cut=buffer[start...].firstIndex(of:10) {
            let line=Data(buffer.prefix(upTo:cut))
            buffer.removeSubrange(...cut)
            start=buffer.startIndex
            if line.count<2048,let m=try? JSONSerialization.jsonObject(with:line) as? Object,let note=m["progress"] as? String {report(note)}
            else {data=line}
        }
    }
    p.waitUntilExit()
    if p.terminationStatus != 0 {return ["error":"适配器启动失败，请检查 应用签名与安装目录。"]}
    return try JSONSerialization.jsonObject(with:data)
}
@MainActor final class Store: ObservableObject {
    @Published var theme=AppTheme.saved {
        didSet {
            AppTheme.preferences?.set(theme.rawValue,forKey:"appearanceMode")
            theme.apply()
        }
    }
    @Published var rows=[Object]()
    @Published var sourceFolder=""
    @Published var row=Object()
    @Published var plan=Object()
    @Published var initialInput=""
    @Published var receipt=Object()
    @Published var eventIDs=Set<Int>()
    @Published var draft=""
    @Published var revised:Object=[:]
    var windowPlan:Object {
        if !excluded.isEmpty {return revised}
        return (plan["plans"] as? Object)?[target] as? Object ?? [:]
    }
    @Published var showingSummary=false
    @Published var wantsSummary=false
    @Published var options=Object()
    @Published var draftEngine=""
    @Published var manualSummary=""
    var summaryRequired:Bool{windowPlan.yes("requiresReview")}
    func resetSummary(){
        showingSummary=false;wantsSummary=false;draft="";draftEngine="";manualSummary="";options=[:]
    }
    func enterSummary(){
        showingSummary=true
        if !shots {options=[:];checkpoint(optionsOnly:true)}
    }
    func checkpoint(optionsOnly:Bool=false,engine:String=""){
        let generate = !engine.isEmpty
        request(["op":generate ? "checkpointRecap":"window","sourceHash":plan.s("sourceHash"),"target":target,"version":plan.s("version"),"row":row,"exclude":Array(excluded),"summaryOptions":optionsOnly,"confirm":generate,"summaryEngine":engine,"confirmedEngine":engine,"evidence":options.s("evidence")]){result in
            guard let result=result as? Object else{return}
            if generate{self.draftEngine=engine;self.draft=result.s("draft")}
            else if optionsOnly{self.options=result}
            else{self.revised=result}
        }
    }
    @Published var excluded=Set<Int>()
    @Published var busy=false
    @Published var error=""

    @Published var demoTab="对话"
    @Published var step=0
    @Published var desktop=true


    @Published var stages=[String]()
    @Published var job=""
    @Published var cancelSent=false
    func cancel(){
        guard !job.isEmpty else{return}
        let path=NSHomeDirectory()+"/Library/Application Support/SessionRelay/cancel-"+job.lowercased()
        cancelSent=FileManager.default.createFile(atPath:path,contents:Data())
    }
    func request(_ q:Object, then:@escaping(Any)->Void) {
        guard !busy else{return}
        busy=true
        stages=[]
        cancelSent=false
        var payload=q
        let token=UUID().uuidString.lowercased()
        job=token
        payload["job"]=token
        let input=payload
        error=""
        DispatchQueue.global(qos:.userInitiated).async {
            let result:Any
            do {
                if input.s("op") == "history" {
                    result = try HistoryLoader.read(input)
                } else {
                    result = try run(input) { note in
                        DispatchQueue.main.async { if self.job == token { self.stages.append(note) } }
                    }
                }
            } catch { result = ["error":error.localizedDescription] }
            DispatchQueue.main.async {
                self.busy=false
                self.job=""
                if self.cancelSent {try? FileManager.default.removeItem(atPath:NSHomeDirectory()+"/Library/Application Support/SessionRelay/cancel-"+token)}
                if let r=result as? Object, r["error"] != nil {self.error=r.s("error")}
                else {then(result)}
            }
        }
    }
    private func refreshSmoke()->Bool {
        let s=Store()
        let row:Object=["uid":"Codex/x","cwd":"/Example/Delta"]
        s.rows=[row]
        let cases:[(Object,Bool)]=[
            (["ok":true,"nativeChanged":true,"project":"busy"],true),
            (["ok":true,"nativeChanged":true,"project":"kept"],true),
            (["ok":true,"nativeChanged":true,"project":"restored"],true),
            (["ok":true,"project":"removed"],true),
            (["ok":true,"project":"removed","desktopListed":true],true),
            (["ok":true,"nativeChanged":true,"desktopRefreshed":true],false),
            (["ok":true,"project":"absent"],false),
            (["ok":false,"reason":"retry"],false),
            (["ok":false,"nativeVerified":true,"nativeChanged":true],true)
        ]
        for (item,expected) in cases {
            s.reportSync(["syncResults":[item]])
            guard s.offersRestart(running:true)==expected,!s.offersRestart(running:false) else{return false}
            s.restartingCodex=true
            guard !s.offersRestart(running:true) else{return false}
            s.restartingCodex=false
            s.clearNotice()
            guard !s.offersRestart(running:true),s.syncStatus.isEmpty else{return false}
        }
        s.reportWithdrawal(["target":"Codex","state":"已撤回"])
        guard s.offersRestart(running:true) else{return false}
        s.reportWithdrawal(["target":"Claude","state":"已撤回"])
        guard !s.offersRestart(running:true) else{return false}
        s.reportDeletion(["deleted":true],row:row)
        guard s.offersRestart(running:true) else{return false}
        s.reportDeletion(["deleted":true,"desktopRefreshed":true],row:row)
        guard !s.offersRestart(running:true) else{return false}
        s.reportSync(["syncResults":[] as [Object]])
        return !s.offersRestart(running:true)
    }
    private func countsSmoke(_ graph:[Object])->Bool {
        let sample=Store()
        let probe:Object=["uid":"Codex/fixture","cwd":"/Demo/A"]
        sample.rows=[probe]
        sample.reportSync(["syncResults":[["uid":"Codex/fixture","ok":true,"project":"removed","desktopListed":true] as Object]])
        guard sample.desktopListed,sample.refreshSuggested,sample.syncStatus.hasPrefix("A · ") else{return false}
        sample.pick("Codex","/Demo/B")
        guard !sample.desktopListed,!sample.refreshSuggested,sample.syncStatus.isEmpty else{return false}
        sample.reportDeletion(["deleted":true,"desktopChanged":false],row:probe)
        guard sample.refreshSuggested else{return false}
        sample.reportDeletion(["uncertain":true],row:probe)
        guard !sample.refreshSuggested,
            Self.needsDesktopRefresh([["ok":true,"nativeChanged":true],["ok":false]]),
            Self.needsDesktopRefresh([["nativeVerified":true,"nativeChanged":true,"ok":false]]),
            !Self.needsDesktopRefresh([["ok":true,"nativeChanged":true,"desktopRefreshed":true]]),
            !Self.needsDesktopRefresh([]) else{return false}
        sample.rows=[];sample.clearNotice()
        let now=Int(Date().timeIntervalSince1970)
        for source in ["AG App","Codex","Claude","agy"] {
            for i in 0..<32 {
                let path=i<25 ? "/Demo/\(i%5)/same" : ""
                sample.rows.append(["src":source,"uid":source+"/\(i)","cwd":path,"bucket":"active",
                                    "outside":i>=25 && source=="AG App","mtime":i==0 ? now:1,"title":"item-\(i)"])
            }
            for bucket in ["archive","trash"] {
                sample.rows.append(["src":source,"uid":source+"/"+bucket,"bucket":bucket,"cwd":"/Hidden"])
            }
        }
        sample.rows += [["src":"AG App","uid":"AG App/x","bucket":"active","archiveGroup":true],
                        ["src":"Codex","uid":"Codex/y","bucket":"active","native":true]]
        for var child in graph where !child.s("treeParent").isEmpty {
            child["cwd"]="/Demo/0/same"
            if child.number("agentDepth")==1 { child["treeParent"]="AG App/0" }
            sample.rows.append(child)
        }
        for source in ["AG App","Codex","Claude","agy"] {
            sample.go(source)
            let counts=HarnessCounts(sample.rows,source)
            let scope=Studio(data:sample).scoped
            let tree=AgentTree(scope:scope,matches:scope,query:false,expanded:["AG App/0"])
            guard counts.projects==5,counts.sessions==32,counts.groups.count==6,
                  counts.groups.reduce(0,{$0+$1.1})==counts.sessions,
                  tree.nodes.filter({$0.level==0}).count==counts.sessions else{return false}
            sample.period="近 7 天";sample.query="item-0"
            guard Studio(data:sample).filtered.count==1,sample.projects(source).reduce(0,{$0+$1.1})==32 else{return false}
        }
        sample.rows=[
            ["src":"Codex","uid":"Codex/1","bucket":"active","codexVisible":true,"native":true],
            ["src":"Codex","uid":"Codex/2","bucket":"active","native":true],
            ["src":"AG App","uid":"AG App/3","bucket":"active","archiveGroup":true],
            ["src":"Claude","uid":"Claude/4","bucket":"archive"],
            ["src":"Codex","uid":"Codex/5","bucket":"trash","native":true,"codexVisible":true],
            ["src":"Codex","uid":"Codex/7","bucket":"dismissed","native":true,"codexVisible":true],
            ["src":"agy","uid":"agy/6","bucket":"dismissed"]]
        sample.go("归档管理")
        let archive=Studio(data:sample).filtered
        let move=BatchPlan(trash:true,rows:archive,scope:[sample.section])
        let stored:Object=["src":"Claude","id":"fixture","uid":"Claude/fixture","claudeStored":true,"bucket":"trash","vaultToken":"fixture-hash"]
        let purge=BatchPlan(trash:true,rows:[stored],scope:["废纸篓"])
        guard purge.claudeCount==1,let items=purge.payload["rows"] as? [Object],items.first?.s("purge")=="purge/fixture",items.first?.s("vaultToken")=="fixture-hash" else{return false}
        guard archive.count==4,move.syncCount==0,move.eligible.count==2,sample.hasLegacy else{return false}
        for key in ["Codex","AG App","旧版标记"]{
            sample.archiveFilter=key
            if Studio(data:sample).filtered.count != (key=="Codex" ? 3:1){return false}
        }
        sample.go("废纸篓")
        let clear=BatchPlan(trash:true,rows:Studio(data:sample).filtered,scope:[sample.section])
        return clear.eligible.count==1 && clear.action=="dismiss" && clear.syncCount==0 && clear.payload.yes("localOnly")
    }
    func smoke() {
        guard let path=ProcessInfo.processInfo.environment["EASYSESSION_TEST_HOME"],
              path.hasPrefix("/"),!FileManager.default.fileExists(atPath:path+"/Library") else {NSApp.terminate(nil);return}
        let file=URL(fileURLWithPath:path).appendingPathComponent("Library/Application Support/SessionRelay/smoke.txt")
        func finish(_ note:String) {
            try? note.write(to:file,atomically:true,encoding:.utf8)
            NSApp.terminate(nil)
        }
        if CommandLine.arguments.contains("--workspace-smoke"){
            request(["op":"library"]){result in
                guard let rows=(result as? Object)?["rows"] as? [Object],rows.count==6 else{finish("reader failure");return}
                let store=Store()
                store.rows=rows
                for src in ["Claude","Codex","AG App","agy"] {
                    let inventory=HarnessCounts(rows,src)
                    guard let repo=inventory.sections.first(where:{$0.linked}),repo.root.scopeName=="Atlas",
                          repo.count==(src=="Codex" ? 2:1),repo.leaves.count==1 else{finish("catalog failure "+src);return}
                    store.pick(src,repo.key)
                    guard Studio(data:store).filtered.count==repo.count,
                          ProjectScope(source:src,paths:repo.paths).members(rows).count==repo.count else{finish("scope failure");return}
                    store.pick(src,repo.leaves[0].0)
                    guard Studio(data:store).filtered.count==repo.count else{finish("leaf failure");return}
                }
                guard let multi=rows.first(where:{$0.directory.hasPrefix("multi:")}),multi.s("cwd").isEmpty else{finish("multi failure");return}
                store.pick("AG App",multi.directory)
                guard Studio(data:store).filtered.count==1 else{finish("multi selection failure");return}
                finish("Five entry points + real Git + multi-root OK")
            }
            return
        }
        guard MessageSelection.state(total:0,excluded:[]) == .off,
              MessageSelection.state(total:2,excluded:[]) == .on,
              MessageSelection.state(total:2,excluded:[1]) == .mixed,
              MessageSelection.state(total:2,excluded:[0,1]) == .off,
              MessageSelection.toggled(total:2,excluded:[]) == [0,1],
              MessageSelection.toggled(total:2,excluded:[1]).isEmpty,
              MessageSelection.toggled(total:2,excluded:[0,1]).isEmpty else {finish("selection failed");return}
        let events:[Object]=(0..<435).map {["seq":$0,"action":["type":"read"],"eligible":true,"index":1,"userIndex":0,"resultIndex":2]}
        let choices=EventChoices(events:events,target:"Codex Desktop",excluded:[])
        let scope=ProjectScope(source:"Claude",cwd:"/Demo/A/Trial")
        let root:Object=["src":"AG App","uid":"AG App/a","cwd":"/Demo","bucket":"active"]
        let child:Object=["src":"AG App","uid":"AG App/b","cwd":"/Demo","treeParent":"AG App/a","agentDepth":1,"bucket":"active"]
        let leaf:Object=["src":"AG App","uid":"AG App/c","cwd":"/Demo","treeParent":"AG App/b","agentDepth":2,"bucket":"active"]
        let graph=[leaf,child,root]
        let collapsed=AgentTree(scope:graph,matches:graph,query:false,expanded:[])
        let branch=AgentTree(scope:graph,matches:graph,query:false,expanded:["AG App/a"])
        let found=AgentTree(scope:graph,matches:[leaf],query:true,expanded:[])
        let orphan=AgentTree(scope:[leaf],matches:[leaf],query:false,expanded:[])
        guard collapsed.selectable.count==1,branch.selectable.count==2,found.nodes.map({$0.level})==[0,1,2],
              found.selectable.map({$0.s("uid")})==["AG App/c"],orphan.selectable.count==1,
              ProjectScope(source:"AG App",cwd:"/Demo").members(graph).count==3,
              (["src":"AG App","outside":true] as Object).directory=="独立对话" else{finish("agent grouping failed");return}
        let fixtures:[Object]=[["src":"Claude","cwd":scope.cwd,"bucket":"active"],["src":"Claude","cwd":"/Demo/B/Trial","bucket":"active"],["src":"Codex","cwd":scope.cwd,"bucket":"active"],["src":"Claude","cwd":scope.cwd,"bucket":"archive"]]
        guard scope.members(fixtures).count==1,FinderLocation(path:path,directory:true).available,!FinderLocation(path:path,directory:false).available,!FinderLocation(path:path+"/missing",directory:true).available else {finish("scope failed");return}
        var picked=Set<String>(), anchor:String?
        let order=["a","b","c","d"]
        toggleSelection("b",order:order,picked:&picked,anchor:&anchor,range:false)
        toggleSelection("d",order:order,picked:&picked,anchor:&anchor,range:true)
        guard picked==["b","c","d"] else {finish("range add failed");return}
        toggleSelection("c",order:order,picked:&picked,anchor:&anchor,range:false)
        toggleSelection("a",order:order,picked:&picked,anchor:&anchor,range:true)
        guard picked==["d"] else {finish("range remove failed");return}
        guard choices.defaults==Set(0..<435),
              EventChoices(events:events,target:"Claude",excluded:[]).defaults==choices.defaults,
              EventChoices(events:events,target:"Codex",excluded:[]).defaults==choices.defaults,
              EventChoices(events:events,target:"agy",excluded:[]).defaults.isEmpty,
              [0,1,2].allSatisfy({EventChoices(events:events,target:"Codex Desktop",excluded:[$0]).allowed.isEmpty})
              else{finish("event defaults failed");return}
        guard SummaryStep.engines("AG App")==["agy","Codex","Claude"],
              SummaryStep.engines("Claude").first=="Claude",
              SummaryStep.engines("Codex").first=="Codex" else {finish("summary order failed");return}
        guard AppTheme.system.scheme == nil, AppTheme.light.scheme == .light,
              AppTheme.dark.scheme == .dark,
              Steps(step:2,withSummary:true,showingSummary:true).current==3,
              Steps(step:3,withSummary:true).current==4,
              Steps(step:3).current==3 else{finish("theme or summary steps failed");return}
        let fixture=Store()
        fixture.tools=[["src":"Codex","target":true],["src":"agy","target":true]]
        for pair in [("Codex","/one/demo"),("Codex","/two/demo"),("Codex",""),("agy","/one/demo")] {
            fixture.rows.append(["src":pair.0,"cwd":pair.1,"bucket":"active","mtime":fixture.rows.count+1])
        }
        fixture.pick("Codex","/one/demo");fixture.go("agy");fixture.go("Codex")
        guard fixture.projects("Codex").count==3,fixture.projects("agy").count==1,fixture.projects("Codex").last?.0=="未归属",fixture.project=="/one/demo",Studio(data:fixture).filtered.count==1 else{finish("project grouping failed");return}
        fixture.project=""
        guard Studio(data:fixture).filtered.map({$0.number("mtime")}) == [3,2,1] else{finish("sort failed");return}
        let demo:[Object]=[
            ["src":"Claude","cwd":"/main/lib","bucket":"active"],
            ["src":"Claude","cwd":"/one/dev","worktreeMain":"/main/lib","bucket":"active"],
            ["src":"Claude","cwd":"/two/dev","worktreeMain":"/main/lib","bucket":"active"],
            ["src":"Claude","cwd":"/other/dev","worktreeMain":"/else/lib","bucket":"active"],
            ["src":"Claude","cwd":"/lost/dev","bucket":"active"],
            ["src":"Codex","cwd":"/one/dev","worktreeMain":"/main/lib","bucket":"active"]]
        let inventory=HarnessCounts(demo,"Claude")
        guard inventory.projects==3,inventory.sessions==5,
              let group=inventory.sections.first(where:{$0.root=="/main/lib"}),group.linked,group.count==3,
              ProjectScope(source:"Claude",paths:group.paths).members(demo).count==3,
              inventory.roots.filter({$0.inProject(group.key)}).count==3,
              inventory.roots.filter({$0.inProject("/one/dev")}).count==1,
              Self.needsDesktopRefresh([["ok":true,"desktopChanged":true]]),
              !Self.needsDesktopRefresh([["ok":false,"desktopChanged":true],["ok":true]]) else{finish("worktree scope failed");return}
        for source in ["Claude","Codex","AG App","agy"] {
            let path="/demo/same",prefix="native:sample:"
            let rows:[Object]=[
                ["src":source,"cwd":path+"/src","scopeKey":prefix+path,"repositoryKey":prefix+"/demo/main","bucket":"active"],
                ["src":source,"cwd":path+"/src","scopeKey":"native:other:"+path,"repositoryKey":"native:other:/demo/main","bucket":"active"],
                ["src":source,"cwd":"","scopeKey":"multi:example","bucket":"active"]]
            let groups=HarnessCounts(rows,source)
            guard groups.projects==3,groups.sections.filter({$0.linked}).count==2,
                rows.filter({$0.inProject("repo:"+prefix+"/demo/main")}).count==1,
                rows[0].directory.scopePath==path,rows[0].directory.scopeName=="same",
                ProjectScope(source:source,paths:[prefix+path]).members(rows).count==1,
                ProjectScope(source:source,paths:["multi:example"]).members(rows).count==1 else{finish("native boundary failed");return}
        }
        guard refreshSmoke() else {finish("Codex refresh fallback failed");return}
        guard countsSmoke(graph) else {finish("harness counts failed");return}
        DispatchQueue.main.asyncAfter(deadline:.now()+35){finish("Timeout "+self.error)}
        request(["op":"list"]) { all in
            let count=(all as? [Object])?.count ?? 0
            self.request(["op":"sample"]) {sample in
                let row=sample as! Object
                self.row=row;self.sourceFolder=row.s("cwd");self.target="agy"
                self.request(["op":"history","row":row]) {history in
                    guard let value=history as? Object,let timeline=value["timeline"] as? [Object],timeline.count==1,
                          timeline[0].s("input").contains("LIME74"),value["items"]==nil,
                          value.s("historyVersion")==HistoryLoader.version(row.s("path")) else {finish("History error");return}
                    self.plan=value
                    self.preparePlan {
                    guard let roots=self.plan["destinationRoots"] as? Object,roots.s("agy").hasSuffix("/SessionRelay"),let items=self.plan["items"] as? [[String]],items.count==2,items[0][1].contains("LIME74") else {finish("Preview error");return}
                    self.request(["op":"create","row":row,"target":"agy","version":self.plan.s("version")]){res in
                        self.receipt=res as! Object
                        self.request(["op":"undo","key":self.receipt.s("key")]){out in
                            let state=(out as! Object).s("state")
                            finish("Lazy history + plan + theme + engine order OK | Project grouping + ordering + switching + status icon + quick filter OK | Catalog "+String(count)+" | preview 2 | AG App fixture -> agy | "+state)
                        }
                    }
                    }
                }
            }
        }
    }
    @Published var tools=[Object]()
    @Published var receipts=[Object]()
    @Published var section="工作台"
    @Published var project=""
    @Published var query=""
    @Published var period="全部时间"
    @Published var panel=false
    @Published var target="Claude"
    @Published var command=""
    @Published var launcher=""
    @Published var pending=""
    @Published var candidate=Object()
    @Published var feedback=""
    @Published var settingsOpen=false
    @Published var removeEmpty=AppTheme.preferences?.object(forKey:"removeEmptyProjects") as? Bool ?? true {
        didSet {AppTheme.preferences?.set(removeEmpty,forKey:"removeEmptyProjects")}
    }
    @Published var refreshSuggested=false
    @Published var expandedRepos=Set<String>()
    @Published var syncStatus=""
    @Published var syncFailures=[String]()
    @Published var desktopListed=false
    @Published var restartingCodex=false
    func offersRestart(running:Bool)->Bool {
        !syncStatus.isEmpty && refreshSuggested && running && !restartingCodex
    }
    func clearNotice(){
        refreshSuggested=false;desktopListed=false;syncFailures=[];syncStatus="";feedback=""
    }
    static func location(_ rows:[Object])->String {
        let roots=Set(rows.map{$0.s("cwd")}.filter{!$0.isEmpty})
        if roots.count>1{return String(roots.count)+" 个目录 · "}
        guard let path=roots.first else{return ""}
        return String((path as NSString).lastPathComponent.prefix(30))+" · "
    }
    func reportDeletion(_ result:Object, row:Object){
        clearNotice()
        refreshSuggested=result.yes("deleted") && !result.yes("desktopRefreshed")
        syncStatus=Self.location([row])+(result.yes("deleted") ? "已从 Codex 永久删除 1 条归档":"结果未确认，请核对 Codex 归档")
    }
    func reportWithdrawal(_ receipt:Object) {
        clearNotice()
        guard receipt.s("target")=="Codex",receipt.s("state")=="已撤回" else{return}
        refreshSuggested = !receipt.yes("desktopRefreshed")
        syncStatus = Self.location([receipt])+"Codex 已撤回副本 · 已请求归档"
    }
    func checkArchive(_ row:Object){
        clearNotice()
        request(["op":"checkArchive","id":row.s("id")]){result in
            guard let r=result as? Object, r["archived"] != nil else {self.error="无法核对归档状态";return}
            let state=r.yes("archived") ? "已归档":"未归档"
            self.desktopListed=r.yes("desktopListed")
            self.refreshSuggested=r.yes("archived") || r.s("project")=="absent"
            let project=self.desktopListed ? " · 服务端项目已移除" : ["present":" · 服务端项目仍在","absent":" · 服务端已移除，桌面待核对","unknown":" · 项目待核对"][r.s("project")] ?? ""
            self.syncStatus=Self.location([row])+"Codex "+state+project
        }
    }
    static func needsDesktopRefresh(_ results:[Object])->Bool {
        results.contains { item in
            (item.yes("ok") || item.yes("nativeVerified")) && !item.yes("desktopRefreshed") &&
            (item.yes("nativeChanged") || item.yes("desktopChanged") || item.s("project")=="removed" || item.yes("desktopListed"))
        }
    }
    func reportSync(_ response:Object){
        let results=response["syncResults"] as? [Object] ?? []
        refreshSuggested=Self.needsDesktopRefresh(results)
        desktopListed=results.contains{$0.yes("desktopListed")}
        syncFailures=results.filter{!$0.yes("ok")}.map{v in
            let title=rows.first{$0.s("uid")==v.s("uid")}?.displayTitle ?? v.s("uid")
            let stage=v.yes("nativeVerified") ? "会话已同步，项目待核对 · " : ""
            return title+" · "+stage+v.s("reason")
        }
        guard !results.isEmpty else{syncStatus="";return}
        let count=results.filter{$0.yes("ok")}.count
        let removed=results.filter{$0.s("project")=="removed"}.count
        let ids=Set(results.map{$0.s("uid")})
        syncStatus=Self.location(rows.filter{ids.contains($0.s("uid"))})+"Codex 已核验 "+String(count)+"/"+String(results.count)
        if desktopListed {syncStatus+=" · 服务端项目已移除"}
        else if removed>0{syncStatus+=" · 服务端已移除 "+String(removed)+" 个空项目关联 · 桌面待核对"}
        else if results.contains(where:{["kept","busy"].contains($0.s("project"))}){syncStatus+=" · 已保留项目"}
        if !syncFailures.isEmpty {syncStatus+=" · 可在会话菜单重试"}
    }
    @Published var focus=false
    var dirty=false
    var shots=CommandLine.arguments.contains("--gallery")
    var destinations:[String] {tools.filter{$0.yes("target")}.map{$0.s("src")}}
    func load(){
        if shots{return}
        request(["op":"library","nativeIndex":true]){value in
            guard let snapshot=value as? Object else{return}
            self.indexUnavailable=snapshot.yes("indexUnavailable")
            self.rows=snapshot["rows"] as? [Object] ?? []
            if self.project.hasPrefix("repo:"), !HarnessCounts(self.rows,self.section).sections.contains(where:{$0.key==self.project}){self.project=""}
            self.receipts=snapshot["receipts"] as? [Object] ?? []
            self.tools=snapshot["adapters"] as? [Object] ?? []
        }
    }
    @Published var indexUnavailable=false
    @Published var archiveFilter="全部"
    var hasLegacy:Bool {rows.contains{$0.s("bucket")=="archive" && !$0.officialArchive}}
    @Published var expandedSources=Set<String>()
    var savedProjects=[String:String]()
    func projects(_ src:String)->[(String,Int)] {
        HarnessCounts(rows,src).groups
    }
    func pick(_ src:String,_ key:String){
        go(src);project=key;savedProjects[src]=key;expandedSources.insert(src)
        if let parent=HarnessCounts(rows,src).sections.first(where:{$0.linked && ($0.key==key || $0.paths.contains(key))}){
            expandedRepos.insert(src+parent.key)
        }
    }
    func go(_ whereTo:String){
        clearNotice()
        if destinations.contains(section) || section=="AG App" {savedProjects[section]=project}
        archiveFilter="全部";section=whereTo; query="";project="";period="全部时间";feedback="";error=""
        if tools.contains(where:{$0.s("src")==whereTo}) {
            expandedSources.insert(whereTo)
            let inventory=HarnessCounts(rows,whereTo)
            let keys=inventory.groups.map{$0.0}+inventory.sections.map{$0.key}
            if let previous=savedProjects[whereTo],keys.contains(previous){project=previous}
        }
    }
    func group(_ r:Object)->Bool {
        let bucket=r.s("bucket")
        if section=="废纸篓" {return bucket=="trash"}
        if section=="归档管理" {
            if archiveFilter=="旧版标记"{return bucket=="archive" && !r.officialArchive}
            return r.officialArchive && (archiveFilter=="全部" || r.s("src")==archiveFilter)
        }
        guard bucket=="active" else{return false}
        if r.yes("native") || r.yes("archiveGroup"){return false}
        if section=="收藏" {return r.number("star")==1}
        return section=="工作台" || section==r.s("src")
    }
    func quick(_ text:String,_ src:String)->[Object] {
        Array(rows.lazy.filter{r in r.activeRoot && (src=="" || src==r.s("src")) && r.matches(text)}.prefix(6))
    }
    func select(_ r:Object,_ destination:String="", initial:ListPreview? = nil){
        guard !busy,!panel else{return}
        sourceFolder=r.s("cwd");row=r;openedThread="";confirmedThread="";draft="";revised=[:];plan=[:];eventIDs=[];excluded=[];command="";receipt=[:];error=""
        step=destination.isEmpty ? 0:1
        resetSummary();desktop=true
        target=destination.isEmpty ? (r.s("src")=="Codex" ? "Claude":"Codex"):destination
        panel=true
        initialInput=""
        if destination.isEmpty {
            if let initial, initial.source == PreviewSource(r), HistoryLoader.version(r.s("path")) == initial.source.version {
                initialInput = String(initial.full.prefix(1024))
            }
            loadHistory()
            return
        }
        request(["op":"preview","row":r]){ value in
            let incoming=value as? Object ?? [:]
            if (incoming["timeline"] as? [Object])?.isEmpty == true {
                self.step=0
                self.loadHistory()
                return
            }
            self.plan=incoming
            self.desktop=self.plan.yes("desktop")
        }
    }
    func showReceipt(_ r:Object){
        resetSummary();plan=[:];revised=[:];openedThread="";confirmedThread="";receipt=r;command="";error="";step=4;panel=true
    }
    func resume(_ r:Object){
        if r.s("src")=="AG App" {
            NSWorkspace.shared.openApplication(at:URL(fileURLWithPath:"/Applications/Antigravity.app"),configuration:.init()){_,_ in}
            return
        }
        sourceFolder=r.s("cwd");row=r;draft="";revised=[:];plan=[:];receipt=[:];command="";launcher="";step = -1;panel=true
        request(["op":"sourcePreview","row":r]){self.command=($0 as? Object)?.s("command") ?? ""}
    }
    func organize(_ r:Object,_ action:String,_ confirmed:Bool=false){
        let native=["codexArchive","codexRestore"].contains(action)
        let sync=native || (action=="trash" && r.syncTrash) || ["repairArchive","repairRestore"].contains(action)
        if (sync || ["trash","syncClaude","deleteCodexArchive","restore"].contains(action)) && !confirmed {
            candidate=r;pending=action;return
        }
        var item=r
        item["syncCodex"]=sync
        let move=r.s("src")=="Claude" && (["trash","syncClaude"].contains(action) || (action=="restore" && r.yes("claudeStored")))
        item["moveClaude"]=move
        if action != "star" {clearNotice()}
        if action=="deleteCodexArchive" {
            guard confirmed,r.officialArchive,r.s("src")=="Codex",!r.yes("indexOnly") else{return}
            request(["op":action,"row":r,"confirm":"delete-archived/"+r.s("id")]){response in
                let result=response as? Object ?? [:]
                self.reportDeletion(result,row:r)
                self.load()
            }
            return
        }
        if native {
            item["confirm"]=r.s("uid")
            request(["op":"codexOrganize","restoreLocal":action=="codexRestore","action":action,"rows":[item],"count":1,"confirm":action,"removeEmpty":removeEmpty]){response in
                self.reportSync(response as? Object ?? [:])
                self.load()
            }
            return
        }
        request(["op":"organize","action":action,"row":item,"removeEmpty":removeEmpty,"confirm":confirmed ? r.s("uid"):""]){value in
            if move {self.feedback=action=="restore" ? "已还原到 Claude Code":"已移出 Claude Code";self.load();return}
            if sync,let response=value as? Object {
                self.feedback=action=="trash" ? "已移入本地废纸篓":""
                self.reportSync(response)
                self.load()
                return
            }
            if let i=self.rows.firstIndex(where:{$0.s("uid")==r.s("uid")}),let updated=value as? Object{
                self.rows[i]=updated
                // Re-resolve children when a parent leaves or rejoins its section.
                if r.s("src")=="AG App" && r.s("bucket") != updated.s("bucket") {self.load()}
                self.feedback=["restore":"已恢复显示","trash":"仅移入本地废纸篓"][action] ?? ""
            }
        }
    }
    @Published var openedThread=""
    @Published var confirmedThread=""
    func openThread(_ r:Object) {
        guard !shots, r.yes("desktop"), r.s("target")=="Codex",r.s("state")=="已回读",r.yes("listed"),
              let id=UUID(uuidString:r.s("id")),let url=URL(string:"codex://threads/"+id.uuidString.lowercased()) else{return}
        confirmedThread=""
        openedThread=""
        if NSWorkspace.shared.open(url) {openedThread=r.s("id");error=""}
        else {error="无法打开 Codex。请检查桌面版安装后重试，无需重新导入。"}
    }
    func deliver(_ result:Any) {
        receipt=result as? Object ?? [:]
        step=4
        openThread(receipt)
        if receipt.yes("desktop"), !openedThread.isEmpty, openedThread==receipt.s("id"), error.isEmpty {
            panel=false
            feedback="已请求打开 Codex。请在项目下核对会话，必要时到迁移记录恢复关联。"
        }
    }
    func send(_ to:String) {
        guard !busy else{return}
        showingSummary=false;step=3;dirty=true
        request(["op":"create","row":row,"target":to,"draft":draft,"includeSummary":wantsSummary,"sourceHash":plan.s("sourceHash"),"version":plan.s("version"),"events":Array(eventIDs),"exclude":Array(excluded),"desktopImport":desktop && to=="Codex"]) {self.deliver($0)}
    }
    func retry(_ r:Object){
        request(["op":"retrySource","key":r.s("key")]){result in
            if let row=result as? Object {self.panel=false;DispatchQueue.main.asyncAfter(deadline:.now()+0.5){self.select(row,"Codex")}}
        }
    }

}
extension Dictionary where Key==String,Value==Any {
    func yes(_ k:String)->Bool { self[k] as? Bool ?? false }
    var activeRoot:Bool {
        s("bucket")=="active" && !yes("native") && !yes("archiveGroup") && s("treeParent").isEmpty
    }
    var repository:String {
        if !s("repositoryKey").isEmpty{return s("repositoryKey")}
        let main=s("worktreeMain")
        return directory.hasPrefix("/") && main.hasPrefix("/") ? main:directory
    }
    func inProject(_ key:String)->Bool {
        key.isEmpty || (key.hasPrefix("repo:") ? repository==String(key.dropFirst(5)):directory==key)
    }
    var officialArchive:Bool {
        (s("src")=="Codex" && yes("native") && yes("codexVisible")) || (s("src")=="AG App" && yes("archiveGroup"))
    }
    var canArchive:Bool {s("src")=="Codex" && yes("codexVisible") && !yes("native") && s("bucket")=="active"}
    var syncTrash:Bool {codexCopy && !yes("native") && s("bucket")=="active"}
    var codexCopy:Bool {s("src")=="Codex" && yes("owned")}
    var directory:String {
        if s("src")=="AG App" && yes("outside"){return "独立对话"}
        if !s("scopeKey").isEmpty{return s("scopeKey")}
        let value=s("cwd")
        return value.hasPrefix("/") ? value:"未归属"
    }
    func matches(_ q:String)->Bool {q.isEmpty || ["title","id","cwd","source","target","src","agyID","key","recap"].contains{s($0).localizedCaseInsensitiveContains(q)}}
    var displayTitle:String { if number("agentDepth")>0 && !s("agentName").isEmpty && s("title")==s("id"){return s("agentName")};return !yes("stale") && !s("shortTitle").isEmpty ? s("shortTitle"):s("title") }
    var folder:String {yes("outside") ? "独立对话":directory.hasPrefix("multi:") ? directory.scopeName:s("cwd").isEmpty ? "未识别项目":URL(fileURLWithPath:s("cwd")).lastPathComponent}
    var date:Date {Date(timeIntervalSince1970:Double(number("mtime")))}
}
// Navigation totals never depend on the current search, date range or expanded rows.
extension String {
    var scopeParts:[Substring] {split(separator:":",maxSplits:2,omittingEmptySubsequences:false)}
    var isScope:Bool {hasPrefix("/") || hasPrefix("native:") || hasPrefix("multi:")}
    var scopePath:String {
        if hasPrefix("repo:"){return String(dropFirst(5)).scopePath}
        if hasPrefix("native:") && scopeParts.count==3{return String(scopeParts[2])}
        return self
    }
    var scopeName:String {
        if hasPrefix("multi:"){return "多根项目 · "+String(dropFirst(6).prefix(6))}
        return (scopePath as NSString).lastPathComponent
    }
    var scopeDetail:String {
        if hasPrefix("repo:"){return String(dropFirst(5)).scopeDetail}
        if hasPrefix("multi:"){return scopeName}
        return scopePath+(hasPrefix("native:") ? " · "+String(dropFirst(7).prefix(6)):"")
    }
}
struct RepoSection {
    let root:String
    let linked:Bool
    let leaves:[(String,Int)]
    let orca:Set<String>
    var key:String {linked ? "repo:"+root:root}
    var paths:Set<String>{Set(leaves.map{$0.0})}
    var count:Int {leaves.reduce(0){$0+$1.1}}
}
struct HarnessCounts {
    let roots:[Object]
    let groups:[(String,Int)]
    var sessions:Int {roots.count}
    var sections:[RepoSection] {
        let byPath=Dictionary(grouping:roots,by:{$0.directory})
        let grouped=Dictionary(grouping:groups,by:{byPath[$0.0]?.first?.repository ?? $0.0})
        return grouped.keys.sorted{
            if $0.isScope != $1.isScope {return $0.isScope}
            if $0.scopePath != $1.scopePath{return $0.scopePath.localizedStandardCompare($1.scopePath) == .orderedAscending}
            return $0.localizedStandardCompare($1) == .orderedAscending
        }.map{ root in
            let leaves=grouped[root] ?? []
            let orca=Set(leaves.compactMap{item in
                byPath[item.0]?.contains(where:{$0.yes("orcaWorkspace")})==true ? item.0:nil
            })
            let ordered=leaves.filter{$0.0==root}+leaves.filter{$0.0 != root}
            return RepoSection(root:root,linked:leaves.contains{$0.0 != root},leaves:ordered,orca:orca)
        }
    }
    var projects:Int {sections.filter{$0.root.isScope}.count}

    init(_ rows:[Object],_ src:String){
        roots=rows.filter{$0.s("src")==src && $0.activeRoot}
        let paths=Dictionary(grouping:roots,by:{$0.directory})
        groups=paths.keys.sorted{a,b in
            if a=="未归属"{return false}
            if b=="未归属"{return true}
            return a.localizedStandardCompare(b) == .orderedAscending
        }.map{($0,paths[$0]!.count)}
    }
}
struct Inspector:View {
    @ObservedObject var data:Store
    @State var withdraw=false
    @State var advanced=false
    @State var copied=false
    var body:some View {
        VStack(alignment:.leading,spacing:18){
            HStack{
                if data.step>0 {Steps(step:data.step,desktop:data.receipt.yes("desktop") || (data.step<4 && data.target=="Codex" && data.desktop),withSummary:data.showingSummary || data.wantsSummary || (data.step>=2 && data.summaryRequired),showingSummary:data.showingSummary)}
                else {Label(data.step==0 ? "会话概览":"继续会话",systemImage:"text.bubble").font(.headline)}
                Spacer()
                if data.busy {ProgressView().controlSize(.small)}
                if data.busy && (data.showingSummary || data.step==0 || (data.step==3 && data.stages.count<=3 || data.stages.last?.contains("确认文件夹信任")==true)){
                    Button(data.cancelSent ? "取消中":"取消"){data.cancel()}.disabled(data.cancelSent)
                }
                Button{data.panel=false}label:{Image(systemName:"xmark.circle.fill").font(.title2)}.buttonStyle(.plain).keyboardShortcut(.cancelAction).disabled(data.busy)
            }
            if !data.error.isEmpty {Text(data.error).foregroundStyle(.red)}
            if !data.receipt.isEmpty {result.disabled(data.busy)}
            else if !data.command.isEmpty {
                Text(data.row.s("title")).font(.title2.bold())
                Text("在终端中执行以下命令会打开原会话。新消息将保存在源工具中。")
                Text(data.command).font(.body.monospaced()).textSelection(.enabled).padding().frost(8)
                if data.row.s("src")=="Claude" {
                    Text("标准 claude 需先认证。请避免使用跳过权限检查的脚本。").foregroundStyle(.orange)
                    Button("选择可信的无跳权启动器…"){
                        let panel=NSOpenPanel()
                        panel.showsHiddenFiles=true
                        panel.directoryURL=FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".local/bin")
                        if panel.runModal() == .OK,let path=panel.url?.path {
                            data.request(["op":"sourcePreview","row":data.row,"launcher":path]){result in
                                data.launcher=path
                                data.command=(result as? Object)?.s("command") ?? ""
                            }
                        }
                    }
                }
                Button("在终端继续"){
                    data.request(["op":"sourcePreview","row":data.row,"launch":true,"launcher":data.launcher,"confirm":data.command]){value in
                        if let obj=value as? Object,!NSWorkspace.shared.open(URL(fileURLWithPath:obj.s("script"))){data.error="无法打开终端，请复制命令"}
                    }
                }.buttonStyle(StoneButton(primary:true))
                Button("复制继续命令"){NSPasteboard.general.clearContents();NSPasteboard.general.setString(data.command,forType:.string)}
            } else if !data.plan.isEmpty {Journey(data:data).disabled(data.busy)}
            else if data.busy && !data.initialInput.isEmpty {
                ScrollView { Readable(data.initialInput).font(.system(size:15)).lineSpacing(4) }
            }
            else if data.busy {Text("正在加载对话与历史事件…").foregroundStyle(Stone.muted)}
            Spacer(minLength:0)
        }.padding(24).frame(width:770,height:650).background(Stone.canvas).buttonStyle(StoneButton()).tint(accent).interactiveDismissDisabled(data.busy)
    }
    func readable(_ message:String)->String {
        guard message.hasPrefix("[历史资料"),let start=message.firstIndex(of:"{"),
              let item=try? JSONSerialization.jsonObject(with:Data(message[start...].utf8)) as? [String:String],
              let text=item.values.first else{return message}
        return (item["summary"] == nil ? "":"摘要 · ")+text
    }
    func chooseClaude(_ row:Object,_ path:String,_ restricted:Bool) {
        data.request(["op":"launchPreview","key":row.s("key"),"tested":restricted,"launcher":path]) {data.receipt=$0 as? Object ?? [:]}
    }
    @ViewBuilder func desktopResult(_ r:Object)->some View {
                if r.s("target")=="Codex" && r.yes("desktop") {
                    Label("服务端关联 "+(r.yes("listed") ? "已核验":"待确认")+"    服务端历史 "+String(r.number("visibleTurns"))+" 轮",systemImage:"folder.badge.checkmark")
                    HStack{
                        if r.yes("listed") && r.s("state")=="已回读" {
                            Button("打开项目目录"){data.request(["op":"workspace","key":r.s("key")]){_ in}}
                        }
                        if !r.s("id").isEmpty && r.s("state") != "已撤回" {
                            Button("核验并恢复项目关联"){data.request(["op":"verifyDesk","key":r.s("key")]){data.deliver($0);data.dirty=true}}
                        }
                    }
                    if r.s("state")=="已回读" {
                        let folder=(r.s("cwd") as NSString).lastPathComponent
                        VStack(alignment:.leading,spacing:10) {
                            Text(["项目",folder,r.s("suggestedTitle").isEmpty ? r.s("id"):r.s("suggestedTitle")].joined(separator:"   ›   ")).font(.headline).textSelection(.enabled)
                            Text("在 Codex 展开项目，核对缩进的会话。若仍显示「暂无聊天」，稍候重新打开原会话；若目录缺失，请核验并恢复关联。").foregroundStyle(Stone.muted)
                            if data.confirmedThread != r.s("id") {
                                Button("我已在项目下看到这条会话"){data.confirmedThread=r.s("id")}
                            }
                        }.padding(14).frost(8)
                    }
                } else if r.s("target")=="Codex" && r.s("state")=="已回读" {
                    Label("CLI 上下文，桌面端可能看不到历史",systemImage:"terminal")
                    Button("保留此副本，重新预览桌面导入…"){data.retry(r)}
                }
    }
    private var archived:Bool {
        data.rows.contains{$0.s("src")=="Codex" && $0.s("id")==data.receipt.s("id") && $0.yes("native")}
    }
    private func launch(_ r:Object,terminal:Bool=false){
        guard !data.shots else{return}
        if r.yes("desktop") && !terminal {
            data.openThread(r)
            if !data.openedThread.isEmpty && data.openedThread==r.s("id") && data.error.isEmpty {data.panel=false}
            else if data.error.isEmpty{data.error="请先核验项目关联。";advanced=true}
            return
        }
        data.request(["op":"terminal","checkLaunch":true,"key":r.s("key"),"launcher":r.s("launcher"),"preview":r.s("command"),"tested":r.yes("tested")]) { value in
            guard let script=(value as? Object)?.s("script"),!script.isEmpty,NSWorkspace.shared.open(URL(fileURLWithPath:script))
            else {data.error="无法打开终端。请检查启动选项或复制命令。";advanced=true;return}
            data.panel=false
            data.feedback="已请求在终端打开。后续操作可从迁移记录继续。"
        }
    }
    private func openAntigravity(_ r:Object){
        guard !data.shots,!data.busy else{return}
        let appURL=URL(fileURLWithPath:"/Applications/Antigravity.app")
        guard FileManager.default.fileExists(atPath:appURL.path) else{data.error="未找到 Antigravity App。";return}
        let open = {
            NSWorkspace.shared.openApplication(at:appURL,configuration:.init()){_,err in
                if err != nil {DispatchQueue.main.async{data.error="未能打开 Antigravity，请手动打开并核对项目。"}}
            }
        }
        if r.yes("nativeVerified"){open();return}
        data.request(["op":"appHandoff","key":r.s("key")]){value in
            guard let result=value as? Object,result.s("cwd")==r.s("cwd"),!result.s("bootstrap").isEmpty else{data.error="转交内容不可用，请重新预览。";return}
            let board=NSPasteboard.general
            board.clearContents()
            guard board.setString(result.s("bootstrap"),forType:.string) else{data.error="未能复制转交内容。";return}
            copied=true
            open()
        }
    }
    private func copyHandoff(_ r:Object){
        guard let s=try? String(contentsOfFile:r.s("path"),encoding:.utf8),!s.isEmpty else{data.error="无法读取交接文件。";return}
        NSPasteboard.general.clearContents()
        copied=NSPasteboard.general.setString(s,forType:.string)
        data.error=copied ? "":"未能复制交接内容。"
    }
    var result:some View {
        let r=data.receipt
        let tool=r.s("target")
        let app=tool=="AG App" && r.s("handoff")=="app"
        let name=app ? "Antigravity App" : tool=="Claude" ? "Claude Code":tool=="agy" ? "Antigravity CLI":r.yes("desktop") ? "Codex Desktop":"Codex CLI"
        let pending=tool=="agy" && r.s("agyID").isEmpty && !r.s("command").isEmpty
        let ready = !archived && !r.s("command").isEmpty && (!r.yes("desktop") || (r.yes("listed") && r.s("state")=="已回读"))
        return VStack(spacing:18){
            ScrollView{
                VStack(alignment:.leading,spacing:18){
                    HStack(spacing:16){
                        Badge(src:tool,size:48)
                        VStack(alignment:.leading,spacing:5){
                            Text(pending ? "交接文件已备好":archived ? "副本已归档":r.yes("desktop") && ready ? (data.confirmedThread==r.s("id") ? "已确认项目会话":"请在项目下核对会话"):r.s("state")=="已回读" ? "已核对目标会话":r.s("state")).font(.title2.bold())
                            Text(r.s("cwd")).foregroundStyle(Stone.muted).lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                        }
                    }
                    if !r.s("suggestedTitle").isEmpty{
                        Text((r.yes("nativeTitle") ? "":"建议标题 · ")+r.s("suggestedTitle")).textSelection(.enabled)
                    }
                    if r.yes("reused"){Label(app ? "已沿用之前的转交记录":"已沿用之前的副本",systemImage:"arrow.clockwise")}
                    if app {
                        if r.yes("nativeVerified"){
                            Label("已核对项目和首轮回复",systemImage:"checkmark.circle")
                            Text(r.s("id")).textSelection(.enabled)
                        } else {
                            Text("打开时将复制转交内容到系统剪贴板。按 ⇧⌘K 选择上方项目，未列出时先添加此文件夹。新建会话后按 ⌘V，核对并发送。")
                            Text("历史分片保留在本机。发送后由 App 创建新会话。").font(.caption).foregroundStyle(Stone.muted)
                            HStack{
                                Button("查看转交文件"){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:r.s("path"))])}
                                Button("发送后核验会话"){data.request(["op":"verifyApp","key":r.s("key")]) {data.deliver($0);data.dirty=true}}
                                if copied {Label("已复制",systemImage:"doc.on.clipboard")}
                            }
                        }
                    }
                    if pending{
                        Text("复制后，在新会话粘贴并提出任务。提交后可回迁移记录关联。")
                        HStack{
                            Button(copied ? "已复制":"复制交接内容"){copyHandoff(r)}
                            Button("查看文件"){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:r.s("path"))])}
                        }
                    }
                    if (r["counts"] as? Object)?.number("整轮引用")==1 || (pending || app) && (r.yes("indexedOnly") || r.yes("statePartial")){
                        Label("部分内容需按本机索引查看。",systemImage:"doc.text.magnifyingglass").foregroundStyle(.orange)
                    }
                    Divider()
                    DisclosureGroup("迁移记录与高级选项",isExpanded:$advanced){
                        VStack(alignment:.leading,spacing:14){
                            if !r.s("path").isEmpty{
                                Text(tool=="agy" || app ? "本机交接文件":"目标会话文件").font(.caption).foregroundStyle(Stone.muted)
                                Text(r.s("path")).textSelection(.enabled)
                            }
                            management(r)
                        }.padding(.top,12)
                    }
                }.frame(maxWidth:.infinity,alignment:.leading).padding(4)
            }
            HStack{
                Button(app && !r.yes("nativeVerified") ? "关闭":"完成"){data.panel=false}
                Spacer()
                if app {Button("打开 Antigravity"){openAntigravity(r)}.controlSize(.large).buttonStyle(StoneButton(primary:true))}
                if ready {Button("打开 "+name){launch(r)}.controlSize(.large).buttonStyle(StoneButton(primary:true))}
            }
        }.onAppear{advanced = (!ready && !app) || !data.error.isEmpty}
        .onChange(of:data.error){_,err in if !err.isEmpty{advanced=true}}
    }
    @ViewBuilder func management(_ r:Object)->some View {
                if r.number("eventCount")>0 {
                    Label("历史事件 \(r.number("eventCount")) 项   ·   结构化工具 \(r.number("nativePairs")) 组   ·   其余见本地索引",systemImage:"list.bullet.rectangle")
                    Button("查看本地事件记录"){
                        if let id=UUID(uuidString:r.s("key")){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:NSHomeDirectory()+"/Library/Application Support/SessionRelay/"+id.uuidString.lowercased()+"/events.json")])}
                    }
                }
                if r.yes("reused"){Label("已找到相同任务，沿用原收据",systemImage:"checkmark.circle")}
                desktopResult(r)
                DisclosureGroup("标识与工作目录"){Text(r.s("source")+"\n"+r.s("id")+"\n"+r.s("cwd")).textSelection(.enabled)}
                Divider()
                if !r.s("command").isEmpty && !data.rows.contains(where:{$0.s("src")=="Codex" && $0.s("id")==r.s("id") && $0.yes("native")}) {
                    DisclosureGroup("终端与启动选项"){VStack(alignment:.leading,spacing:12){
                    if r.s("target")=="Claude" {
                        Text("请登录标准 CLI 或选择无跳权参数的可信启动器。").foregroundStyle(.orange)
                        HStack {
                            Button("标准 Claude"){chooseClaude(r,"",false)}
                            Button("受限 Claude"){chooseClaude(r,"",true)}
                            Button("选择可信启动器…"){
                                let panel=NSOpenPanel()
                                panel.canChooseDirectories=false
                                panel.allowsMultipleSelection=false
                                panel.showsHiddenFiles=true
                                panel.directoryURL=FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".local/bin")
                                if panel.runModal() == .OK,let url=panel.url {chooseClaude(r,url.path,true)}
                            }
                        }
                        Text("手选文件仅本次生效。请选择可信、原样转发参数的 Claude 启动器。受限选项仅提供 Read 和 Edit，脚本自身不受 CLI 限制。").font(.caption).foregroundStyle(Stone.muted)
                    }
                    if r.s("target")=="agy" {
                        let editing=r["tested"] as? Bool ?? false
                        Button(editing ? "恢复默认启动方式":"仅本次使用沙箱并自动接受编辑"){
                            data.request(["op":"launchPreview","key":r.s("key"),"tested":!editing]) {data.receipt=$0 as? Object ?? [:]}
                        }
                        Text("仅在可信目录启用自动接受编辑。").font(.caption).foregroundStyle(Stone.muted)
                    }
                    Text(r.s("command")).font(.system(.body,design:.monospaced)).textSelection(.enabled)
                    if r.yes("desktop"){Button("在终端打开"){launch(r,terminal:true)}}
                    Button("复制启动命令"){
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(r.s("command"),forType:.string)
                    }
                    }}
                    if r.s("target")=="agy" && !r.s("agyID").isEmpty {
                        Text("已关联，可按 ID 恢复。撤回仅移走交接入口，保留本地分片和 agy 会话。")
                        Text(r.s("agyID")).textSelection(.enabled)
                    } else if r.s("target")=="agy" {
                        Button("查找并关联已创建的 agy 会话"){
                            data.request(["op":"link","key":r.s("key")]) {data.deliver($0);data.dirty=true}
                        }
                    }

                    Divider()
                    Button("撤回未变化的副本",role:.destructive){withdraw=true}.popover(isPresented:$withdraw,arrowEdge:.top){
                        CompactConfirm(title:"撤回此副本",detail:"请先关闭目标会话。Codex 将归档，其他副本移入本机收据目录。",action:"撤回",danger:true,cancel:{withdraw=false}){
                            withdraw=false
                            guard !data.shots else{return}
                            data.request(["op":"undo","key":r.s("key")]){result in data.panel=false;data.go("迁移记录");data.reportWithdrawal(result as? Object ?? [:]);data.load()}
                        }
                    }
                }
                if data.rows.contains(where:{$0.s("src")=="Codex" && $0.s("id")==r.s("id") && $0.yes("native")}) {Label("副本已归档，请在归档管理中核对。",systemImage:"archivebox")}
                if !r.s("manifest").isEmpty {
                    Button("本地索引 · "+r.s("checkpointMode")+" · "+String(r.number("historyCount"))+" 条记录"){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:r.s("manifest"))])}
                }
                Text("收据  "+r.s("key")).font(.caption).foregroundStyle(Stone.muted).textSelection(.enabled)
    }
}
