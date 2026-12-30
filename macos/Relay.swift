import SwiftUI
import AppKit

typealias Object = [String:Any]
extension Dictionary where Key == String, Value == Any {
    func s(_ key:String)->String { self[key] as? String ?? "" }
    func number(_ key:String)->Int { self[key] as? Int ?? 0 }
}
func run(_ input:Object,report:@escaping(String)->Void) throws -> Any {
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
    @Published var rows=[Object]()
    @Published var row=Object()
    @Published var plan=Object()
    @Published var receipt=Object()
    @Published var eventIDs=Set<Int>()
    @Published var excluded=Set<Int>()
    @Published var busy=false
    @Published var error=""

    @Published var demoTab="对话"
    @Published var step=0
    @Published var desktop=true


    @Published var stages=[String]()
    @Published var job=""
    @Published var settings=false
    @Published var ai=false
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
            do {result=try run(input){note in DispatchQueue.main.async{if self.job==token {self.stages.append(note)}}}} catch {result=["error":error.localizedDescription]}
            DispatchQueue.main.async {
                self.busy=false
                self.job=""
                if self.cancelSent {try? FileManager.default.removeItem(atPath:NSHomeDirectory()+"/Library/Application Support/SessionRelay/cancel-"+token)}
                if let r=result as? Object, r["error"] != nil {self.error=r.s("error")}
                else {then(result)}
            }
        }
    }
    func smoke() {
        guard let path=ProcessInfo.processInfo.environment["EASYSESSION_TEST_HOME"],
              path.hasPrefix("/"),!FileManager.default.fileExists(atPath:path+"/Library") else {NSApp.terminate(nil);return}
        let file=URL(fileURLWithPath:path).appendingPathComponent("Library/Application Support/SessionRelay/smoke.txt")
        func finish(_ note:String) {
            try? note.write(to:file,atomically:true,encoding:.utf8)
            NSApp.terminate(nil)
        }
        let fixture=Store()
        fixture.tools=[["src":"Codex","target":true],["src":"agy","target":true]]
        for pair in [("Codex","/one/demo"),("Codex","/two/demo"),("Codex",""),("agy","/one/demo")] {
            fixture.rows.append(["src":pair.0,"cwd":pair.1,"bucket":"active","mtime":fixture.rows.count+1])
        }
        fixture.pick("Codex","/one/demo");fixture.go("agy");fixture.go("Codex")
        guard fixture.projects("Codex").count==3,fixture.projects("agy").count==1,fixture.projects("Codex").last?.0=="未归属",fixture.project=="/one/demo",Studio(data:fixture).filtered.count==1 else{finish("project grouping failed");return}
        fixture.project=""
        guard Studio(data:fixture).filtered.map({$0.number("mtime")}) == [3,2,1] else{finish("sort failed");return}
        DispatchQueue.main.asyncAfter(deadline:.now()+35){finish("Timeout "+self.error)}
        request(["op":"list"]) { all in
            let count=(all as? [Object])?.count ?? 0
            self.request(["op":"sample"]) {sample in
                let row=sample as! Object
                self.row=row
                self.request(["op":"preview","row":row]) {p in
                    self.plan=p as! Object
                    guard let items=self.plan["items"] as? [[String]],items.count==2,items[0][1].contains("LIME74") else {finish("Preview error");return}
                    self.request(["op":"create","row":row,"target":"agy","version":self.plan.s("version")]){res in
                        self.receipt=res as! Object
                        self.request(["op":"undo","key":self.receipt.s("key")]){out in
                            let state=(out as! Object).s("state")
                            finish("Project grouping + ordering + switching + status icon + quick filter OK | Catalog "+String(count)+" | preview 2 | AG App fixture -> agy | "+state)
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
    @Published var focus=false
    var dirty=false
    var shots=CommandLine.arguments.contains("--gallery")
    var destinations:[String] {tools.filter{$0.yes("target")}.map{$0.s("src")}}
    func load(){
        if shots{return}
        request(["op":"library"]){value in
            guard let snapshot=value as? Object else{return}
            self.rows=snapshot["rows"] as? [Object] ?? []
            self.receipts=snapshot["receipts"] as? [Object] ?? []
            self.tools=snapshot["adapters"] as? [Object] ?? []
        }
    }
    @Published var expandedSources=Set<String>()
    var savedProjects=[String:String]()
    func projects(_ src:String)->[(String,Int)] {
        let active=rows.filter{$0.s("src")==src && $0.s("bucket")=="active" && !$0.yes("native")}
        let paths=Dictionary(grouping:active,by:{$0.directory})
        return paths.keys.sorted{a,b in
            if a=="未归属"{return false}
            if b=="未归属"{return true}
            return a.localizedStandardCompare(b) == .orderedAscending
        }.map{($0,paths[$0]!.count)}
    }
    func pick(_ src:String,_ key:String){
        go(src);project=key;savedProjects[src]=key;expandedSources.insert(src)
    }
    func go(_ whereTo:String){
        if destinations.contains(section) || section=="AG App" {savedProjects[section]=project}
        section=whereTo; query="";project="";period="全部时间";feedback="";error=""
        if tools.contains(where:{$0.s("src")==whereTo}) {
            expandedSources.insert(whereTo)
            let keys=projects(whereTo).map{$0.0}
            if let previous=savedProjects[whereTo],keys.contains(previous){project=previous}
        }
    }
    func group(_ r:Object)->Bool {
        let bucket=r.s("bucket")
        if section=="废纸篓" {return bucket=="trash"}
        if section=="本地归档" {return bucket=="archive"}
        guard bucket=="active" else{return false}
        if section=="Codex 归档" {return r.yes("native")}
        if r.yes("native"){return false}
        if section=="收藏" {return r.number("star")==1}
        return section=="工作台" || section==r.s("src")
    }
    func quick(_ text:String,_ src:String)->[Object] {
        Array(rows.lazy.filter{r in r.s("bucket")=="active" && !r.yes("native") && (src=="" || src==r.s("src")) && r.matches(text)}.prefix(6))
    }
    func select(_ r:Object,_ destination:String=""){
        guard !busy,!panel else{return}
        row=r;plan=[:];eventIDs=[];excluded=[];command="";receipt=[:];error=""
        step=destination.isEmpty ? 0:1
        ai=false;desktop=true
        target=destination.isEmpty ? (r.s("src")=="Codex" ? "Claude":"Codex"):destination
        panel=true
        request(["op":"preview","row":r]){self.plan=$0 as? Object ?? [:];self.ai=self.cache["fields"] != nil && !self.cache.yes("stale");self.desktop=self.plan.yes("desktop")}
    }
    func showReceipt(_ r:Object){
        openedThread="";confirmedThread="";receipt=r;command="";error="";step=4;panel=true
    }
    func resume(_ r:Object){
        if r.s("src")=="AG App" {
            NSWorkspace.shared.openApplication(at:URL(fileURLWithPath:"/Applications/Antigravity.app"),configuration:.init()){_,_ in}
            return
        }
        row=r;plan=[:];receipt=[:];command="";launcher="";step = -1;panel=true
        request(["op":"sourcePreview","row":r]){self.command=($0 as? Object)?.s("command") ?? ""}
    }
    func organize(_ r:Object,_ action:String,_ confirmed:Bool=false){
        if ["trash","nativeArchive","nativeRestore"].contains(action) && !confirmed {
            candidate=r;pending=action;return
        }
        request(["op":"organize","action":action,"row":r,"confirm":confirmed ? r.s("uid"):""]){value in
            if action.hasPrefix("native"){self.load();return}
            if let i=self.rows.firstIndex(where:{$0.s("uid")==r.s("uid")}),let updated=value as? Object{
                self.rows[i]=updated
                self.feedback=["archive":"已归档到本机","restore":"已恢复到会话库","trash":"已移入本地废纸篓"][action] ?? ""
            }
        }
    }
    var cache:Object {plan["cache"] as? Object ?? [:]}
    var summary:Object {(ai ? cache["fields"]:plan["local"]) as? Object ?? [:]}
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
    }
    func send(_ to:String) {
        guard !busy else{return}
        step=3;dirty=true
        request(["op":"create","row":row,"target":to,"version":plan.s("version"),"events":Array(eventIDs),"exclude":Array(excluded),"desktopImport":desktop && to=="Codex"]) {self.deliver($0)}
    }
    func retry(_ r:Object){
        request(["op":"retrySource","key":r.s("key")]){result in
            if let row=result as? Object {self.panel=false;DispatchQueue.main.asyncAfter(deadline:.now()+0.5){self.select(row,"Codex")}}
        }
    }
    func ask(_ config:Object){
        request(["op":"recap","row":row,"payload":plan.s("payload"),"settings":config,"version":plan.s("version")]){result in
            self.plan["cache"]=result
            self.ai=true;self.dirty=true
        }
    }
}
extension Dictionary where Key==String,Value==Any {
    func yes(_ k:String)->Bool { self[k] as? Bool ?? false }
    var directory:String {
        let value=s("cwd")
        return value.hasPrefix("/") ? (value as NSString).standardizingPath:"未归属"
    }
    func matches(_ q:String)->Bool {q.isEmpty || ["title","id","cwd","source","target","src","agyID","key","recap"].contains{s($0).localizedCaseInsensitiveContains(q)}}
    var displayTitle:String { !yes("stale") && !s("shortTitle").isEmpty ? s("shortTitle"):s("title") }
    var folder:String {s("cwd").isEmpty ? "未识别项目":URL(fileURLWithPath:s("cwd")).lastPathComponent}
    var date:Date {Date(timeIntervalSince1970:Double(number("mtime")))}
}
struct Inspector:View {
    @ObservedObject var data:Store
    @State var confirm=false
    @State var withdraw=false
    var body:some View {
        VStack(alignment:.leading,spacing:18){
            HStack{
                if data.step>0 {Steps(step:data.step,desktop:data.receipt.yes("desktop") || (data.step<4 && data.target=="Codex" && data.desktop))}
                else {Label(data.step==0 ? "会话概览":"继续会话",systemImage:"text.bubble").font(.headline)}
                Spacer()
                if data.busy {ProgressView().controlSize(.small)}
                if data.busy && (data.step==0 || (data.step==3 && data.stages.count<=3 || data.stages.last?.contains("确认文件夹信任")==true)){
                    Button(data.cancelSent ? "取消中":"取消"){data.cancel()}.disabled(data.cancelSent)
                }
                Button{data.panel=false}label:{Image(systemName:"xmark.circle.fill").font(.title2)}.buttonStyle(.plain).keyboardShortcut(.cancelAction).disabled(data.busy)
            }
            if !data.error.isEmpty {Text(data.error).foregroundStyle(.red)}
            if !data.receipt.isEmpty {result.disabled(data.busy)}
            else if !data.command.isEmpty {
                Text(data.row.s("title")).font(.title2.bold())
                Text("在终端中执行以下命令会打开原会话。新消息将保存在源工具中。")
                Text(data.command).font(.body.monospaced()).textSelection(.enabled).padding().background(.quaternary,in:RoundedRectangle(cornerRadius:12))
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
                }.buttonStyle(.borderedProminent)
                Button("复制继续命令"){NSPasteboard.general.clearContents();NSPasteboard.general.setString(data.command,forType:.string)}
            } else if !data.plan.isEmpty {Journey(data:data).disabled(data.busy)}
            Spacer(minLength:0)
        }.padding(24).frame(width:770,height:650).background(Color(nsColor:.windowBackgroundColor)).interactiveDismissDisabled(data.busy)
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
                            Button(data.openedThread==r.s("id") ? "重新打开原会话":"打开 Codex 桌面版"){data.openThread(r)}.buttonStyle(.borderedProminent)
                        }
                        if !r.s("id").isEmpty && r.s("state") != "已撤回" {
                            Button("核验并恢复项目关联"){data.request(["op":"verifyDesk","key":r.s("key")]){data.deliver($0);data.dirty=true}}
                        }
                    }
                    if r.s("state")=="已回读" {
                        let folder=(r.s("cwd") as NSString).lastPathComponent
                        VStack(alignment:.leading,spacing:10) {
                            Text(["项目",folder,r.s("suggestedTitle").isEmpty ? r.s("id"):r.s("suggestedTitle")].joined(separator:"   ›   ")).font(.headline).textSelection(.enabled)
                            Text("在 Codex 展开项目，核对缩进的会话。若仍显示「暂无聊天」，稍候重新打开原会话；若目录缺失，请核验并恢复关联。").foregroundStyle(.secondary)
                            if data.confirmedThread != r.s("id") {
                                Button("我已在项目下看到这条会话"){data.confirmedThread=r.s("id")}
                            }
                        }.padding(14).background(.quaternary,in:RoundedRectangle(cornerRadius:12))
                    }
                } else if r.s("target")=="Codex" && r.s("state")=="已回读" {
                    Label("CLI 上下文，桌面端可能看不到历史",systemImage:"terminal")
                    Button("保留此副本，重新预览桌面导入…"){data.retry(r)}
                }
    }
    var result:some View {
        let r=data.receipt
        return ScrollView {
            VStack(alignment:.leading,spacing:18){
                HStack {Badge(src:r.s("src"));Text(r.s("src"));Image(systemName:"arrow.right");Badge(src:r.s("target"));Text(r.s("target"))}.font(.title2.bold())
                if r.yes("desktop") && r.s("state")=="已回读" {
                    let verified=data.confirmedThread==r.s("id")
                    Label(verified ? "你已确认项目下的会话":"桌面项目树待确认",systemImage:verified ? "checkmark.circle.fill":"sidebar.left")
                        .font(.title3.bold()).foregroundStyle(verified ? Color.teal:Color.orange)
                } else {Text(r.s("state")).foregroundStyle(r.s("state").contains("未") ? Color.orange:Color.teal).font(.title3.bold())}
                if !r.s("suggestedTitle").isEmpty && !r.yes("desktop") {
                    Text(r.yes("nativeTitle") ? "会话标题" : "建议标题 · 仅储存在本地收据").font(.caption).foregroundStyle(.secondary)
                    Text(r.s("suggestedTitle")).textSelection(.enabled)
                }
                if r.number("eventCount")>0 {
                    Label("历史事件 \(r.number("eventCount")) 项   ·   结构化读取 \(r.number("nativePairs")) 组   ·   其余为文字引用",systemImage:"list.bullet.rectangle")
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
                        Text("手选文件仅本次生效。请选择可信、原样转发参数的 Claude 启动器。受限选项仅提供 Read 和 Edit，脚本自身不受 CLI 限制。").font(.caption).foregroundStyle(.secondary)
                    }
                    if r.s("target")=="agy" {
                        let editing=r["tested"] as? Bool ?? false
                        Button(editing ? "恢复默认启动方式":"仅本次使用沙箱并自动接受编辑"){
                            data.request(["op":"launchPreview","key":r.s("key"),"tested":!editing]) {data.receipt=$0 as? Object ?? [:]}
                        }
                        Text("仅在可信目录启用自动接受编辑。").font(.caption).foregroundStyle(.secondary)
                    }
                    Text(r.s("command")).font(.system(.body,design:.monospaced)).textSelection(.enabled)
                    Button("在终端打开"){
                        data.request(["op":"terminal","key":r.s("key"),"launcher":r.s("launcher"),"preview":r.s("command"),"tested":r["tested"] as? Bool ?? false]) { value in
                            if let obj=value as? Object, !NSWorkspace.shared.open(URL(fileURLWithPath:obj.s("script"))) {data.error="请改用复制启动命令"}
                        }
                    }.buttonStyle(.borderedProminent)
                    Button("复制启动命令"){
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(r.s("command"),forType:.string)
                    }
                    }}
                    if r.s("target")=="agy" && !r.s("agyID").isEmpty {
                        Text("已按完整交接文本关联，可按 ID 恢复。撤回仅移走交接文本，保留 agy 会话。")
                        Text(r.s("agyID")).textSelection(.enabled)
                    } else if r.s("target")=="agy" {
                        Text("仅生成本地文本。启动 agy 后自行审阅并粘贴可分享部分，再输入新任务。只有完整文本匹配才能关联新会话。请勿上传私人资料。")
                        Button("查找并关联已创建的 agy 会话"){
                            data.request(["op":"link","key":r.s("key")]) {data.deliver($0);data.dirty=true}
                        }
                        Button("在 Finder 显示交接文件"){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:r.s("path"))])}
                    }

                    Divider()
                    Button("撤回未变化的副本",role:.destructive){withdraw=true}.alert("撤回此副本？",isPresented:$withdraw){
                        Button("取消",role:.cancel){}
                        Button("撤回",role:.destructive){data.request(["op":"undo","key":r.s("key")]){_ in data.panel=false;data.go("迁移记录");data.load()}}
                    } message:{Text("请先关闭目标会话。Codex 将归档，其他副本移入本机收据目录。")}
                }
                if data.rows.contains(where:{$0.s("src")=="Codex" && $0.s("id")==r.s("id") && $0.yes("native")}) {Label("副本已归档，请在 Codex 归档中恢复。",systemImage:"archivebox")}
                Text("收据  "+r.s("key")).font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
            }.frame(maxWidth:.infinity,alignment:.leading)
        }
    }
}
