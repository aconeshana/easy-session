import SwiftUI

struct ProjectScope {
    let source:String
    let paths:Set<String>
    init(source:String,cwd:String){self.init(source:source,paths:[cwd])}
    init(source:String,paths:Set<String>){self.source=source;self.paths=paths}
    var cwd:String {paths.count==1 ? paths.first!.scopeDetail : ""}

    func members(_ rows:[Object])->[Object] {
        rows.filter{$0.s("src")==source && paths.contains($0.directory) && $0.s("bucket")=="active" && !$0.yes("native") && !$0.yes("archiveGroup")}
            .sorted{($0.directory,$0.s("uid"))<($1.directory,$1.s("uid"))}
    }
}

struct FinderLocation:View {
    let path:String
    let directory:Bool
    var available:Bool {
        var folder:ObjCBool=false
        return path.hasPrefix("/") && FileManager.default.fileExists(atPath:path,isDirectory:&folder) && folder.boolValue==directory
    }
    var body:some View {
        Button {
            guard available else{return}
            if directory { NSWorkspace.shared.selectFile(nil,inFileViewerRootedAtPath:path) }
            else { NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:path)]) }
        } label:{
            Label(directory ? "打开目录":"显示会话文件",systemImage:directory ? "folder":"doc")
        }.disabled(!available)
    }
}

struct BatchPlan: Identifiable {
    let id = UUID()
    let trash: Bool
    let rows: [Object]
    let scope: [String]
    var projectScope:ProjectScope?=nil

    var clear:Bool {scope.first=="废纸篓"}
    var action:String {clear ? "dismiss":(trash ? "trash":"codexArchive")}
    var destination:String {clear ? "清空废纸篓":(trash ? "移入废纸篓":"在 Codex 归档")}
    var symbol:String {trash ? "trash":"archivebox"}
    var eligible:[Object] {
        if clear {return rows.filter{$0.s("bucket")=="trash"}}
        return rows.filter{!$0.yes("indexOnly") && (trash ? ["active","archive"].contains($0.s("bucket")) : $0.canArchive)}
    }
    var claudeCount:Int {eligible.filter{clear ? $0.yes("claudeStored") : trash && $0.s("src")=="Claude"}.count}
    var notice:String {
        if clear {return claudeCount>0 ? "永久删除 "+String(claudeCount)+" 条已移出的 Claude 记录及附件，其他仅清除本地条目":"仅清除本地条目，保留原生会话"}
        var parts=[String]()
        if claudeCount>0 {parts.append("移出 Claude Code "+String(claudeCount)+" 条及附件")}
        if syncCount>0 {parts.append("归档 Codex "+String(syncCount)+" 条")}
        if eligible.count>syncCount+claudeCount {parts.append(parts.isEmpty ? "仅在本地隐藏 · 保留原生会话":"其余仅本地隐藏")}
        return parts.joined(separator:" · ")
    }
    var syncCount:Int {clear ? 0 : (trash ? eligible.filter{$0.syncTrash}.count:eligible.count)}
    var removalPossible:Bool {eligible.contains{$0.syncTrash}}
    var payload: Object {
        let items: [Object] = eligible.map { row in
            let uid = row.s("uid")
            var item:Object=["src":row.s("src"),"id":row.s("id"),"uid":uid,"confirm":uid,"rev":row.number("rev")]
            if row.s("src")=="Claude" && (clear ? row.yes("claudeStored"):trash) {
                for key in ["path","previewVersion","cwd","title","mtime","vaultToken","claudeStored"] {item[key]=row[key]}
                item["moveClaude"]=true
                if clear {item["purge"]="purge/"+row.s("id")}
            }
            if !clear && (!trash || row.syncTrash) {item["syncCodex"]=trash;item["path"]=row.s("path");item["previewVersion"]=row.s("previewVersion")}
            return item
        }
        var result:Object = ["op":trash ? "batchOrganize":"codexOrganize","localOnly":clear,"action":action,"confirm":action,"count":items.count,"rows":items]
        if let scope=projectScope {
            result["projectSrc"]=scope.source
            result["projectPaths"]=scope.paths.sorted()
        }
        return result
    }
}

struct BatchReview: View {
    let plan: BatchPlan
    @ObservedObject var data: Store
    let submit: () -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var finalCheck = false
    @State private var submitted = false

    var body: some View {
        let rows = plan.eligible
        let skipped = plan.rows.count - rows.count
        VStack(alignment:.leading,spacing:14) {
            HStack(spacing:8) {
                Image(systemName:plan.symbol).foregroundStyle(Stone.muted)
                Text(plan.destination+" · \(rows.count) 条")
                    .font(.system(size:15,weight:.semibold))
            }
            if plan.claudeCount>0 {Text(plan.notice).font(.callout)} else if plan.clear {
                Text("只清除所选本地条目，保留原始会话和文件夹。").font(.callout)
            } else if plan.syncCount>0 {
                Label("同步归档 "+String(plan.syncCount)+" 条 Codex 会话"+(data.removeEmpty && plan.removalPossible ? " · 移除空项目":""),systemImage:"archivebox").font(.callout)
                if plan.syncCount<rows.count {Text("其余仅在本地整理").font(.caption).foregroundStyle(Stone.muted)}
            }
            let childCount=rows.filter{$0.number("agentDepth")>0}.count
            if childCount>0 {Text("含 \(childCount) 条子代理记录").font(.callout).foregroundStyle(Stone.muted)}
            if let project=plan.projectScope {
                Text(verbatim:project.paths.count==1 ? project.cwd : "\(project.source) · \(project.paths.count) 个工作区 · 全部活跃会话").font(.callout).foregroundStyle(Stone.muted)
                    .lineLimit(1).truncationMode(.middle).help(project.cwd)
            }
            ScrollView {
                LazyVStack(spacing:0) {
                    ForEach(rows.indices,id:\.self) { index in
                        let row = rows[index]
                        HStack(spacing:9) {
                            Badge(src:row.s("src"),size:18)
                            if row.number("agentDepth")>0 {Image(systemName:"arrow.turn.down.right").foregroundStyle(Stone.muted)}
                            OrcaBadge(row:row)
                            Text(verbatim:row.displayTitle).lineLimit(1)
                            if row.yes("claudeStored"){Text("永久删除").font(.caption).foregroundStyle(Stone.waiting)}
                            Spacer(minLength:4)
                            if let scope=plan.projectScope,scope.paths.count>1 {
                                Text(verbatim:row.directory.scopeDetail).font(.caption).foregroundStyle(Stone.muted)
                                    .lineLimit(1).truncationMode(.middle).frame(width:165,alignment:.trailing)
                            } else if plan.projectScope == nil {
                                Text(verbatim:row.folder).font(.callout).foregroundStyle(Stone.muted)
                                    .lineLimit(1).truncationMode(.middle).frame(maxWidth:100,alignment:.trailing)
                            }
                        }
                        .frame(height:34).padding(.horizontal,10)
                        .help(row.displayTitle+"\n"+row.s("cwd"))
                    }
                }
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(height:CGFloat(min(7,rows.count))*34)
            .padding(.vertical,3)
            .background(Stone.card.opacity(0.84),in:RoundedRectangle(cornerRadius:10,style:.continuous))
            if skipped>0 {Text("跳过 \(skipped) 条不可操作的会话").font(.callout).foregroundStyle(Stone.waiting)}
            HStack(spacing:8) {
                Label(plan.clear ? "清空后无法在本机恢复":"可恢复",systemImage:plan.clear ? "exclamationmark.circle":"arrow.uturn.backward.circle")
                    .font(.callout).foregroundStyle(Stone.muted)

                Spacer()
                Button("取消"){dismiss()}.keyboardShortcut(.cancelAction)
                Button("下一步"){finalCheck=true}.buttonStyle(StoneButton(primary:true))
                    .disabled(rows.isEmpty || submitted)
                    .popover(isPresented:$finalCheck,attachmentAnchor:.rect(.bounds),arrowEdge:.top) {
                        CompactConfirm(title:plan.destination+" · "+String(rows.count)+" 条",detail:plan.notice,action:plan.trash ? plan.destination:"确认归档",danger:plan.trash,attestation:plan.claudeCount==0 ? "":(plan.clear ? "确认永久删除，无法恢复":"已关闭 Claude Code 会话"),cancel:{finalCheck=false}){
                            guard !submitted,!data.shots else{return}
                            submitted=true;finalCheck=false;submit()
                        }.preferredColorScheme(data.theme.scheme)
                    }
            }
        }
        .buttonStyle(StoneButton()).padding(18).frame(width:428).background(Stone.canvas)
        .onChange(of:data.demoTab) { _,stage in
            if data.shots {finalCheck = stage=="BatchFinal"}
        }
    }
}

struct SelectionDot:View {
    let checked:Bool
    var body:some View{
        Image(systemName:checked ? "checkmark.circle.fill":"circle")
            .symbolRenderingMode(.palette)
            .foregroundStyle(checked ? Color.white:Color.secondary,Color.blue)
            .font(.system(size:18,weight:.medium)).fixedSize().accessibilityHidden(true)
    }
}

func toggleSelection(_ id:String,order:[String],picked:inout Set<String>,anchor:inout String?,range:Bool){
    if range,let start=anchor,let a=order.firstIndex(of:start),let b=order.firstIndex(of:id){
        let span=order[min(a,b)...max(a,b)]
        if picked.contains(start){picked.formUnion(span)}else{picked.subtract(span)}
    }else{
        if !picked.insert(id).inserted {picked.remove(id)}
        anchor=id
    }
}

struct BatchActions:View {
    let rows:[Object]
    let scope:[String]
    var projects:ProjectScope?=nil
    var all=false
    @Binding var review:BatchPlan?
    var body:some View{
        HStack(spacing:12){
            if let projects {
                Text("\(projects.paths.count) 工作区 · \(rows.count) 条").font(.caption).monospacedDigit()
            } else {
                Text("已选 \(rows.count) 条会话").font(.callout.weight(.medium)).monospacedDigit()
            }
            Spacer(minLength:0)
            let archive=scope.first=="归档管理"
            let bin=scope.first=="废纸篓"
            if archive || bin {
                let plan=BatchPlan(trash:true,rows:rows,scope:scope)
                let title=bin ? (all ? "清空废纸篓":"清除所选") : (all ? "全部移到废纸篓":"移入废纸篓")
                Button(role:.destructive){review=plan}label:{Label(title,systemImage:"trash")}
                    .disabled(plan.eligible.isEmpty).buttonStyle(StoneButton())
            }else{
                ForEach([false,true],id:\.self){trash in
                    let plan=BatchPlan(trash:trash,rows:rows,scope:scope,projectScope:projects)
                    Button(role:trash ? .destructive:nil){review=plan} label:{
                        Image(systemName:plan.symbol).font(.system(size:15)).frame(width:28,height:26)
                    }.buttonStyle(.plain).foregroundStyle(plan.eligible.isEmpty ? Color.secondary:(trash ? Color.red:Color.blue))
                        .accessibilityLabel(Text(plan.destination))
                        .disabled(plan.eligible.isEmpty).help(plan.eligible.isEmpty ? "所选会话不支持原生归档":plan.destination)
                }
            }
        }.padding(.horizontal,12).padding(.vertical,6).frost(12,material:true)
    }
}

struct ProjectSettings:View {
    @ObservedObject var data:Store
    var body:some View{
        VStack(alignment:.leading,spacing:18){
            HStack{
                Label("设置",systemImage:"gearshape").font(.headline)
                Spacer()
                Button{data.settingsOpen=false}label:{Image(systemName:"xmark.circle.fill").font(.title2)}
                    .buttonStyle(.plain).keyboardShortcut(.cancelAction).accessibilityLabel("关闭")
            }
            HStack(spacing:12){
                Badge(src:"Codex",size:32)
                VStack(alignment:.leading,spacing:4){
                    Text("移除空项目").font(.body.weight(.medium))
                    Text("移除服务端关联，桌面可能需手动移除。")
                        .font(.callout).foregroundStyle(Stone.muted)
                }
                Spacer()
                Toggle("移除空项目",isOn:$data.removeEmpty).labelsHidden().toggleStyle(.switch)
            }.padding(14).frost(12)
        }.padding(20).frame(width:440).background(Stone.canvas)
    }
}

struct SyncNotice:View {
    @ObservedObject var data:Store
    @State private var details=false
    var body:some View{
        HStack{
            VStack(alignment:.leading,spacing:2){
            Label(data.syncStatus,systemImage:data.syncFailures.isEmpty ? "archivebox":"exclamationmark.triangle")
                if data.desktopListed {
                    Text("侧栏仍有登记，重启后若仍显示，请从项目菜单移除。").font(.caption).foregroundStyle(Stone.muted)
                }
            }
            if !data.syncFailures.isEmpty {
                Button("详情"){details=true}.popover(isPresented:$details){
                    ScrollView{Text(verbatim:data.syncFailures.joined(separator:"\n")).textSelection(.enabled).padding()}.frame(width:340,height:160)
                }
            }
            Spacer()
            if data.restartingCodex {ProgressView().controlSize(.small);Text("正在重启 Codex…")}
            else if data.offersRestart(running:guide || data.shots || running != nil) {
                Button("重启 Codex"){prepare()}
                    .popover(isPresented:$guide,attachmentAnchor:.rect(.bounds),arrowEdge:.top){
                        CompactConfirm(title:"重启 Codex",detail:selectedApp?.localizedName=="ChatGPT" ? "将退出并重新打开包含 Codex 的 ChatGPT 应用。":"将正常退出并重新打开。",action:"重启",attestation:"已确认所有任务结束且工作已保存",cancel:{guide=false}){restart()}
                    }
                Button("稍后"){data.clearNotice()}
            }else{
                Button{data.syncStatus=""}label:{Image(systemName:"xmark")}.buttonStyle(.plain).accessibilityLabel("关闭")
            }
        }.font(.callout).padding(10).frost(10)
        .onChange(of:data.demoTab){_,stage in if data.shots && stage=="RefreshGuide"{prepare()}}
    }
    @State private var guide=false

    @State private var selectedApp:NSRunningApplication?
    private var running:NSRunningApplication? {NSRunningApplication.runningApplications(withBundleIdentifier:"com.openai.codex").first}
    private func prepare(){selectedApp=running;guide=true}
    private func restart(){
        guide=false
        guard !data.shots,!data.restartingCodex else{return}
        guard let app=selectedApp,app.processIdentifier==running?.processIdentifier else{data.error=DesktopRestart.Failure.changed.rawValue;return}
        data.restartingCodex=true
        Task { @MainActor in
            defer{data.restartingCodex=false}
            do{
                _=try await DesktopRestart.restart(app,checked:true)
                data.refreshSuggested=false
                data.syncStatus="Codex 已重新启动 · 请核对侧栏"
                data.feedback=""
            }catch{
                data.error=(error as? DesktopRestart.Failure)?.rawValue ?? "请手动打开 Codex"
            }
        }
    }
}

struct CompactConfirm:View {
    let title:String
    let detail:String
    let action:String
    var danger=false
    var attestation=""
    let cancel:()->Void
    let confirm:()->Void
    @State private var checked=false
    var body:some View {
        VStack(alignment:.leading,spacing:12){
            Text(verbatim:title).font(.headline).lineLimit(2)
            Text(verbatim:detail).font(.callout).foregroundStyle(Stone.muted).fixedSize(horizontal:false,vertical:true)
            if !attestation.isEmpty {Toggle(attestation,isOn:$checked).toggleStyle(.checkbox).font(.callout)}
            HStack(spacing:8){
                Spacer()
                Button("取消",role:.cancel,action:cancel).keyboardShortcut(.cancelAction)
                Button(action,role:danger ? .destructive:nil,action:confirm)
                    .buttonStyle(StoneButton(primary:!danger)).disabled(!attestation.isEmpty && !checked)
            }
        }.buttonStyle(StoneButton()).padding(14).frame(width:286).background(Stone.canvas)
    }
}

struct RowConfirm:View {
    @ObservedObject var data:Store
    var body:some View {
        let r=data.candidate
        let act=data.pending
        let move=r.s("src")=="Claude" && (["trash","syncClaude"].contains(act) || (act=="restore" && r.yes("claudeStored")))
        let remove=act=="deleteCodexArchive"
        let restore=["codexRestore","repairRestore","restore"].contains(act)
        let local=act=="trash" && !r.syncTrash
        let label=move ? (act=="restore" ? "还原到 Claude Code":"移出 Claude Code") : ["deleteCodexArchive":"永久删除","trash":"移入废纸篓","codexArchive":"在 Codex 归档","codexRestore":"取消归档","repairRestore":"在 Codex 恢复","restore":"恢复显示"][act] ?? "同步到 Codex"
        let effect=move ? (act=="restore" ? "还原会话及专属附件，不覆盖同名文件":"会话及专属附件移入废纸篓，可还原") : remove ? "从 Codex 永久删除这条归档，无法恢复。":restore ? (act=="restore" ? "仅恢复本地显示":"在 Codex 取消归档并恢复显示"):local ? "仅在本地隐藏 · 保留原生会话":(data.removeEmpty && r.codexCopy ? "在 Codex 归档并移除空项目 · 保留目录":"在 Codex 归档，可恢复")
        CompactConfirm(title:label+" · "+r.displayTitle,detail:effect,action:label,danger:remove || act=="trash",attestation:move ? "已关闭 Claude Code 会话" : remove ? "确认删除 Codex 原始记录":"",cancel:{data.pending=""}){
            guard !data.busy,!data.shots,data.pending==act else{return}
            data.pending=""
            data.organize(r,act,true)
        }
    }
}
