import SwiftUI
import AppKit
import CryptoKit

func tone(_ src:String)->Color {
    switch src {case "Codex":return Stone.adaptive(0x345eac,0x98baff);case "Claude":return Stone.adaptive(0x9e4827,0xffab86);case "AG App":return Stone.adaptive(0x754b99,0xd5a5ff);case "agy":return accent;default:return accent}
}
struct Badge:View {
    let src:String
    var size:CGFloat=36
    @Environment(\.colorScheme) var scheme
    static func localIcon(_ app:String)->NSImage? {
        let path="/Applications/"+app+".app"
        return FileManager.default.fileExists(atPath:path) ? NSWorkspace.shared.icon(forFile:path) : nil
    }
    static let app=localIcon("Antigravity")
    static let claude: NSImage? = {
        // Load only the verified local mark. Never fetch artwork at runtime.
        let fm = FileManager.default
        var files = [Bundle.main.url(forResource:"ClaudeCode",withExtension:"svg")].compactMap { $0 }
        for root in [".vscode", ".vscode-insiders", ".antigravity", ".cursor"] {
            let dir = fm.homeDirectoryForCurrentUser.appendingPathComponent(root+"/extensions")
            let names = (try? fm.contentsOfDirectory(atPath:dir.path)) ?? []
            for name in names where name.hasPrefix("anthropic.claude-code-") {
                files.append(dir.appendingPathComponent(name+"/resources/claude-logo.svg"))
            }
        }
        for file in files {
            guard let meta = try? file.resourceValues(forKeys:[.fileSizeKey,.isRegularFileKey]),
                  meta.isRegularFile == true, meta.fileSize == 1696,
                  let bytes = try? Data(contentsOf:file),
                  SHA256.hash(data:bytes).map({ String(format:"%02x",$0) }).joined() == "a3101f3047a119aa11825ad9369510f0c472428c8c52d420e31bc62db44a8364",
                  let image = NSImage(data:bytes), image.isValid else {continue}
            image.size = NSSize(width:16,height:16)
            image.isTemplate = false
            return image
        }
        return localIcon("Claude")
    }()
    static var claudeImage: Image {
        if let claude { return Image(nsImage: claude).renderingMode(.original) }
        return Image(systemName: "terminal.fill")
    }
    static func codex(_ variant:String)->NSImage? {
        for name in ["Codex","ChatGPT"] {
            if let img=NSImage(contentsOfFile:"/Applications/"+name+".app/Contents/Resources/icon-codex-"+variant+".png"){return img}
        }
        return nil
    }
    static let light=codex("light")
    static let dark=codex("dark-color")
    var brand:NSImage? {
        switch src{
        case "Codex":return scheme == .dark ? Self.dark:Self.light
        case "AG App","agy":return Self.app
        default:return nil
        }
    }
    var body:some View {
        Group{
            if src == "Claude" {
                Self.claudeImage.resizable().scaledToFit().foregroundStyle(.orange)
            } else if let b=brand{Image(nsImage:b).resizable().scaledToFit().clipShape(RoundedRectangle(cornerRadius:size*0.22))}
            else{Image(systemName:"app.dashed")}
        }.frame(width:size,height:size).accessibilityLabel(src)
    }
}
struct MigrationButton: View {
    let destination: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            if destination == "Claude" {
                Label { Text("迁移到 Claude Code") } icon: { Badge.claudeImage }
            } else {
                Text(destination=="AG App" ? "Antigravity App · 新会话转交" : "迁移到 " + destination)
            }
        }
    }
}

private func moreMenu<Content:View>(_ help:String, @ViewBuilder content:()->Content)->some View {
    Menu(content:content) { Image(systemName:"ellipsis.circle") }
        .menuIndicator(.hidden).menuStyle(.borderlessButton).fixedSize()
        .accessibilityLabel(Text(help)).help(help)
}

struct HarnessTile:View {
    let tool:Object
    let rows:[Object]
    @State private var hover=false
    var body:some View {
        let src=tool.s("src")
        let color=tone(src)
        let active=HarnessCounts(rows,src).roots
        let days=(0...6).reversed().map{i in active.filter{Calendar.current.isDate($0.date,inSameDayAs:Calendar.current.date(byAdding:.day,value:-i,to:Date())!)}.count}
        return VStack(alignment:.leading,spacing:11){
            HStack(spacing:8){
                Badge(src:src,size:31)
                Text(tool.s("name")).font(.headline).lineLimit(1).minimumScaleFactor(0.8)
                Spacer(minLength:1)
                Image(systemName:"chevron.right").font(.caption.bold()).foregroundStyle(Stone.muted)
            }
            HStack(alignment:.bottom){
                Text("\(active.count)").font(.system(size:30,weight:.semibold,design:.rounded))
                Spacer()
                HStack(alignment:.bottom,spacing:4){
                    ForEach(days.indices,id:\.self){i in
                        Capsule().fill(color.opacity(days[i]==0 ? 0.15:0.8)).frame(width:6,height:3+CGFloat(days[i])*24/CGFloat(max(1,days.max() ?? 0)))
                    }
                }.padding(.bottom,5).help("近七日按最后修改日统计\n"+days.map(String.init).joined(separator:" / "))
            }
            HStack(spacing:4) {
                Image(systemName:tool.yes("available") ? "checkmark.circle.fill":"circle.dashed").foregroundStyle(tool.yes("available") ? Stone.success:.secondary)
                Text(tool.yes("available") ? "已安装":"未检测到")
                Spacer()
                Text(tool.s("cap"))
            }.font(.caption).foregroundStyle(Stone.muted)
        }.padding(15).frost(13,hover:hover).onHover{hover=$0}
    }
}
struct OrcaBadge:View {
    let row:Object
    var body:some View {
        let direct=row.yes("orca")
        if direct || row.yes("orcaWorkspace") {
            Text(direct ? "ORCA":"ORCA 工作区")
                .font(.caption2.weight(.semibold)).fixedSize()
                .foregroundStyle(direct ? Stone.ink:Stone.muted)
                .padding(.horizontal,5).padding(.vertical,1)
                .background(Stone.ink.opacity(direct ? 0.10:0.055),in:RoundedRectangle(cornerRadius:4))
                .help(direct ? "ORCA 记录与原生会话 ID 一致":"已核对 ORCA 工作区，未确认会话由 ORCA 发起")
        }
    }
}

struct Entry:View {
    let selecting:Bool
    let selection:Set<String>
    let toggle:()->Void
    var checked:Bool {selection.contains(r.s("uid"))}
    @ObservedObject var data:Store
    let r:Object
    @State private var hover=false
    @State private var loaded: ListPreview?
    @State private var showingInput = false
    var match:String?=nil
    private var source: PreviewSource { PreviewSource(r) }
    private var preview: ListPreview? { loaded?.source == source ? loaded : nil }
    var canMigrate:Bool {if let preview{return preview.turns>0};return r.number("agentDepth")==0}
    var src:String {r.s("src")}
    var body:some View {
        HStack(spacing:12){
            Button{
                if selecting {
                    toggle()
                } else {data.select(r, initial:preview)}
            }label:{
                HStack(spacing:12){
                    if selecting {
                        SelectionDot(checked:checked)
                    }
                    Badge(src:src)
                    VStack(alignment:.leading,spacing:5){
                        Text(r.displayTitle).lineLimit(1).font(.system(size:14,weight:.medium))
                        if let match {Text(verbatim:match).font(.callout).foregroundStyle(Stone.muted).lineLimit(1).help(match)} else if let preview, !preview.subtitle.isEmpty {
                            Text(verbatim: preview.subtitle)
                                .font(.callout).foregroundStyle(Stone.muted).lineLimit(1)
                                .help(String(preview.full.prefix(1000)))
                        }
                        HStack(spacing:6){
                            if let preview {
                                Text(preview.turns==0 ? "无用户输入 · 只读":"\(preview.turns) 轮").monospacedDigit().fixedSize()
                                    .padding(.horizontal, 6).padding(.vertical, 1)
                                    .background(Stone.ink.opacity(0.1),in:RoundedRectangle(cornerRadius:5))
                            }
                            if r.yes("stale"){Text("摘要已过期").foregroundStyle(.orange)};Text(src).fontWeight(.medium).foregroundStyle(tone(src))
                            if r.number("agentDepth")>0 {
                                Label("子代理 · L"+String(r.number("agentDepth")),systemImage:"arrow.turn.down.right").fixedSize().help(r.s("agentName"))
                                if !r.s("agentStatus").isEmpty {Text(r.s("agentStatus")).lineLimit(1)}
                            }
                            OrcaBadge(row:r)
                            Image(systemName:"folder")
                            Text(r.folder).lineLimit(1).truncationMode(.middle).help(r.s("cwd"))
                            if r.yes("native"){Text("Codex 已归档")}
                            if r.yes("claudeStored"){Text("已移出 Claude Code")}
                            else if src=="Claude" && r.s("bucket")=="trash"{Text(r.yes("vaultConflict") ? "编号冲突":"仅本地隐藏")}
                            else if r.yes("indexOnly"){Text("文件不可用")}
                            else if r.officialArchive && r.s("bucket")=="trash"{Text("本地废纸篓")}
                            else if r.officialArchive && r.s("bucket")=="dismissed"{Text("本地已清除")}
                        }.font(.caption).foregroundStyle(Stone.muted)
                    }
                    Spacer(minLength:4)
                    Text(r.date.formatted(.relative(presentation:.numeric))).font(.caption).foregroundStyle(Stone.muted)
                }.padding(.horizontal,12).frame(height:80).contentShape(Rectangle())
            }.buttonStyle(.plain)
            .accessibilityAddTraits(selecting && checked ? .isSelected : [])
            if !selecting {
            Button{data.organize(r,"star")}label:{Image(systemName:r.number("star")==1 ? "star.fill":"star").foregroundStyle(r.number("star")==1 ? Color.orange:Color.secondary)}.buttonStyle(.plain).help("切换收藏")
            if canMigrate {Menu {destinations} label:{Label("迁移",systemImage:"arrow.triangle.swap").foregroundStyle(accent)}.menuStyle(.borderlessButton).fixedSize().padding(.horizontal,9).padding(.vertical,5).frost(8,hover:hover).help("选择目标工具")}
            moreMenu("管理会话"){actions}
                .popover(isPresented:Binding(get:{!data.pending.isEmpty && data.candidate.s("uid")==r.s("uid")},set:{if !$0 && data.candidate.s("uid")==r.s("uid"){data.pending=""}}),attachmentAnchor:.rect(.bounds),arrowEdge:.top){
                    RowConfirm(data:data)
                }
            }
        }.padding(.trailing,selecting ? 0:12).frame(height:80).background(selecting && checked ? Color.blue.opacity(0.10) : hover ? accent.opacity(0.07):Color.clear,in:RoundedRectangle(cornerRadius:10)).contentShape(Rectangle()).onHover{hover=$0}.contextMenu{if !selecting {actions}}
        .task(id: source, priority: .utility) {
            let current = source
            showingInput = false
            let value = await ListPreviewCache.shared.read(current)
            if !Task.isCancelled { loaded = value }
        }
        .popover(isPresented: $showingInput) {
            ScrollView {
                Text(verbatim: preview?.full ?? "").textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading).padding()
            }.frame(width: 460, height: 260)
        }
    }
    @ViewBuilder var destinations:some View {
        ForEach(data.destinations.filter{$0 != src},id:\.self){dest in
            MigrationButton(destination:dest){data.select(r,dest)}
        }
    }
    @ViewBuilder var actions:some View {
        if let preview, !preview.full.isEmpty {
            Button("查看最后一次输入") { showingInput = true }
        }
        Button("查看对话"){data.select(r, initial:preview)}
        if canMigrate {Menu("迁移到"){destinations}}
        if !r.yes("native") && !r.yes("claudeStored"){
            Button(src=="AG App" ? "打开 Antigravity（手选会话）":"继续原会话…"){data.resume(r)}
        }
        FinderLocation(path:r.s("path"),directory:false)
        FinderLocation(path:r.s("cwd"),directory:true)
        Divider()
        if r.s("bucket") != "active" {
            Button(r.yes("claudeStored") ? "还原到 Claude Code":"恢复本地显示"){data.organize(r,"restore")}.disabled(r.yes("vaultConflict"))
            if src=="Claude" && r.s("bucket")=="trash" && !r.yes("claudeStored") && !r.yes("vaultConflict"){
                Button("从 Claude Code 移出…"){data.organize(r,"syncClaude")}
            }
        } else if r.canArchive {
            Button("归档"){data.organize(r,"codexArchive")}
        } else if r.yes("native") && r.yes("codexVisible") {
            Button("取消归档"){data.organize(r,"codexRestore")}
        } else {
            Text(src=="Codex" ? "当前 Codex 列表不可操作":"原生归档只读或不可用")
        }
        if r.officialArchive && src=="Codex"{
            if r.s("bucket") != "active" {Button("取消归档并恢复显示"){data.organize(r,"codexRestore")}}
            Button("从 Codex 永久删除…",role:.destructive){data.organize(r,"deleteCodexArchive")}
        }
        if ["active","archive"].contains(r.s("bucket")) {Button("移入废纸篓",role:.destructive){data.organize(r,"trash")}}
        if r.codexCopy {
            if r.s("bucket") != "active" || r.yes("native"){
                Button("核对 Codex 状态"){data.checkArchive(r)}
            }
            if r.yes("pendingSync"){
                Button("重试同步"){data.organize(r,r.yes("syncRestore") ? "repairRestore":"repairArchive")}
            } else if r.s("bucket") != "active" && !r.yes("native"){
                Button("同步到 Codex"){data.organize(r,"repairArchive")}

            }
        }
    }
}
struct Studio:View {
    @ObservedObject var data:Store
    @FocusState private var focused:Bool
    @State private var tilesHeight:CGFloat=134
    var logs:Bool {data.section=="迁移记录"}
    var current:String {data.tools.first{$0.s("src")==data.section}?.s("name") ?? data.section}
    func nav(_ name:String,_ symbol:String,_ title:String?=nil)->some View {
        let selected=name==data.section
        return Button{data.go(name)}label:{
            HStack(spacing:10){
                if title != nil {Badge(src:name,size:20)} else {Image(systemName:symbol).frame(width:18).foregroundStyle(selected ? accent:tone(name))}
                Text(title ?? name).lineLimit(1)
                Spacer()
                if name=="迁移记录"{Text("\(data.receipts.count)").font(.caption)}
            }.font(.system(size:13,weight:selected ? .semibold:.regular)).padding(.horizontal,10).frame(height:34).background(accent.opacity(selected ? 0.14:0),in:RoundedRectangle(cornerRadius:8)).overlay(RoundedRectangle(cornerRadius:8).strokeBorder(accent.opacity(selected ? 0.23:0))).contentShape(Rectangle())
        }.buttonStyle(.plain)
    }
    func tree(_ t:Object)->some View {
        let src=t.s("src")
        let open=data.expandedSources.contains(src)
        let counts=HarnessCounts(data.rows,src)
        let paths=counts.groups
        let sections=counts.sections
        return VStack(alignment:.leading,spacing:2){
            Button{
                if open && data.section==src{resetBatch();data.expandedSources.remove(src)}
                else{data.go(src)}
            }label:{
                HStack(spacing:8){
                    Image(systemName:open ? "chevron.down":"chevron.right").font(.caption2).frame(width:10)
                    Badge(src:src,size:21)
                    Text(t.s("name")).fontWeight(.medium)
                    Spacer()
                    Text(String(counts.sessions)).foregroundStyle(Stone.muted).font(.caption.monospacedDigit())
                        .help("\(counts.sessions) 条会话 · \(counts.projects) 个项目")
                        .accessibilityLabel("\(counts.sessions) 条会话")
                }.padding(.horizontal,8).frame(height:33).contentShape(Rectangle())
            }.buttonStyle(.plain)
            if open {
                let keys=paths.map{$0.0}.filter{$0.isScope}
                if projectSource==src {
                    HStack{
                        Button(projectsPicked.count==keys.count ? "取消全选":"全选 \(keys.count)"){
                            projectsPicked=projectsPicked.count==keys.count ? []:Set(keys)
                            projectAnchor=nil
                        }.help("仅当前 Harness 的已归属工作区")
                        Spacer()
                        Button("完成"){resetBatch()}.keyboardShortcut(.cancelAction)
                    }.buttonStyle(.plain).foregroundStyle(Color.blue).padding(.leading,28).padding(.trailing,8).frame(height:29)
                }else{
                    HStack(spacing:2){
                        projectLink(src,"","全部会话",counts.sessions,false)
                        if data.section==src && !keys.isEmpty && !selecting && projectSource.isEmpty {
                            Button("选择"){resetBatch();projectSource=src}.buttonStyle(.plain).foregroundStyle(Color.blue)
                                .help("选择项目").accessibilityLabel("选择项目").padding(.trailing,6)
                        }
                    }
                }
                ForEach(sections,id:\.key){section in
                    if projectSource != src || section.root.isScope {
                        let label=section.root.scopeName
                        let detail=sections.filter{ $0.root.scopeName==label}.count>1
                        if section.linked {repositoryLink(src,section,label,detail)}
                        else {projectLink(src,section.root,label,section.count,detail)}
                    }
                }
            }
        }
    }
    @ViewBuilder func repositoryLink(_ src:String,_ repo:RepoSection,_ label:String,_ detail:Bool)->some View {
        let token=src+repo.key
        let open=data.expandedRepos.contains(token)
        HStack(spacing:0){
            Button{
                if !data.expandedRepos.insert(token).inserted {data.expandedRepos.remove(token)}
            }label:{Image(systemName:open ? "chevron.down":"chevron.right").font(.caption2).frame(width:18,height:26)}
                .buttonStyle(.plain).accessibilityLabel((open ? "折叠 ":"展开 ")+label)
            projectLink(src,repo.key,label,repo.count,detail,parent:repo)
        }.padding(.leading,13)
        if open {
            if projectSource != src {
                Button{resetBatch();data.pick(src,repo.key)}label:{
                    HStack{Text("全部项目会话");Spacer();Text(String(repo.count)).monospacedDigit()}
                    .font(.caption).padding(.horizontal,8).frame(height:25).contentShape(Rectangle())
                }.buttonStyle(.plain).foregroundStyle(Stone.muted).padding(.leading,45)
            }
            ForEach(repo.leaves.indices,id:\.self){i in
                let path=repo.leaves[i].0
                let name=path.scopeName
                let same=repo.leaves.filter{$0.0.scopeName==name}.count>1
                projectLink(src,path,path==repo.root ? "主工作区":name,repo.leaves[i].1,same,nested:true,orca:repo.orca.contains(path))
            }
        }
    }
    func projectLink(_ src:String,_ key:String,_ label:String,_ count:Int,_ detail:Bool,parent:RepoSection?=nil,nested:Bool=false,orca:Bool=false)->some View{
        let picking=projectSource==src
        let members=parent?.paths ?? Set([key])
        let token=parent?.root ?? key
        let location=token.scopePath
        let active=picking ? members.isSubset(of:projectsPicked) : data.section==src && data.project==key
        let mixed=picking && !active && !members.isDisjoint(with:projectsPicked)
        return HStack(spacing:4){
            Button{
                if picking && parent != nil {
                    if active {projectsPicked.subtract(members)}else{projectsPicked.formUnion(members)}
                    projectAnchor=nil
                }else if picking {
                    let order=HarnessCounts(data.rows,src).sections.flatMap{$0.leaves}.map{$0.0}.filter{$0.isScope}
                    toggleSelection(key,order:order,picked:&projectsPicked,anchor:&projectAnchor,range:NSEvent.modifierFlags.contains(.shift))
                }else{resetBatch();data.pick(src,key)}
            }label:{
                HStack(spacing:7){
                    if mixed {Image(systemName:"minus.circle.fill").foregroundStyle(.blue)} else if picking {SelectionDot(checked:active)} else {Image(systemName:parent != nil ? "folder.badge.gearshape":nested ? "arrow.triangle.branch":key.isEmpty ? "list.bullet":key=="未归属" ? "tray":key=="独立对话" ? "bubble.left":"folder").foregroundStyle(active ? accent:Color.secondary)}
                    VStack(alignment:.leading,spacing:2){
                        Text(label).lineLimit(1).truncationMode(.middle)
                        if detail{Text(token.hasPrefix("native:") ? token.scopeDetail:(location as NSString).deletingLastPathComponent).font(.caption2).foregroundStyle(Stone.muted).lineLimit(1).truncationMode(.middle)}
                    }
                    Spacer(minLength:2)
                    if orca{Text("ORCA").font(.system(size:9,weight:.medium)).foregroundStyle(Stone.muted).fixedSize()}
                    Text(String(count)).font(.caption.monospacedDigit()).foregroundStyle(Stone.muted).fixedSize()
                }.font(.callout).padding(.leading,9).padding(.trailing,3).padding(.vertical,6).contentShape(Rectangle())
            }.buttonStyle(.plain).help(key.isEmpty ? label:token.scopeDetail)
                .accessibilityAddTraits(active ? .isSelected:[])
            if token.isScope && projectSource.isEmpty && !selecting {
                moreMenu("管理项目 · "+(detail ? token.scopeDetail:label)){
                    if token.hasPrefix("multi:"){
                        ForEach(data.rows.first(where:{$0.s("src")==src && $0.directory==token})?["nativeRoots"] as? [String] ?? [],id:\.self){path in
                            Menu(path){FinderLocation(path:path,directory:true)}
                        }
                    }else{FinderLocation(path:location,directory:true)}
                    Divider()
                    Button(role:.destructive) {
                        let scope=ProjectScope(source:src,paths:members)
                        let all=scope.members(data.rows)
                        guard !all.isEmpty else{return}
                        review=BatchPlan(trash:true,rows:all,scope:batchScope,projectScope:scope)
                    } label:{Label("移入废纸篓",systemImage:"trash")}
                        .disabled(data.busy || review != nil)
                }
            }
        }.padding(.trailing,7).background(active ? accent.opacity(0.15):Color.clear,in:RoundedRectangle(cornerRadius:7)).padding(.leading,parent != nil ? 0:nested ? 42:22)
    }
    @State private var expandedAgents=Set<String>()
    @State var pageSize=60
    @State private var projectSource=""
    @State private var projectsPicked=Set<String>()
    @State private var projectAnchor:String?
    @State private var sessionAnchor:String?
    @State private var selecting=false
    @State private var selection=Set<String>()
    @State private var review:BatchPlan?
    var batchScope:[String] {[data.section,data.project,data.period,data.query.isEmpty ? "" : "搜索 · "+data.query,data.archiveFilter]}
    func resetBatch() {
        projectSource="";projectsPicked=[];projectAnchor=nil;sessionAnchor=nil
        selection=[]
        selecting=false
        review=nil
    }
    func applyBatch(_ plan:BatchPlan) {
        guard review?.id==plan.id,!data.busy,!data.shots else{return}
        review=nil
        let chosen=plan.projectScope?.members(data.rows) ?? AgentTree(scope:scoped,matches:filtered,query:!term.isEmpty,expanded:expandedAgents).selectable.filter{selection.contains($0.s("uid"))}
        guard batchScope==plan.scope,chosen.count==plan.rows.count,
              zip(chosen,plan.rows).allSatisfy({a,b in
                  a.s("uid")==b.s("uid") && a.number("rev")==b.number("rev") && a.s("bucket")==b.s("bucket")
              }) else {resetBatch();data.error="筛选或会话状态已变化，请重新选择";return}
        data.clearNotice()
        var payload=plan.payload
        payload["removeEmpty"]=data.removeEmpty
        data.request(payload){result in
            if !plan.trash, let response=result as? Object {
                resetBatch();data.reportSync(response);data.load();return
            }
            guard let response=result as? Object, response.number("changed")==plan.eligible.count else {
                data.error="请刷新列表核对处理结果";return
            }
            resetBatch()
            if let scope=plan.projectScope {
                if scope.paths.contains(data.savedProjects[scope.source] ?? "") {data.savedProjects[scope.source]=nil}
                if data.section==scope.source && (scope.paths.contains(data.project) || plan.rows.contains(where:{$0.inProject(data.project)})) {data.pick(scope.source,"")}
            }
            data.reportSync(response)
            data.feedback=plan.clear ? "已从废纸篓移除 \(plan.eligible.count) 条":"已移入废纸篓 · \(plan.eligible.count) 条"
            data.load()
        }
    }
    var sidebar:some View {
        VStack(alignment:.leading,spacing:4){
            HStack(spacing:9){
                Image(systemName:"arrow.left.arrow.right").font(.headline.bold()).foregroundStyle(Stone.onAction).frame(width:30,height:30).background(Stone.action,in:RoundedRectangle(cornerRadius:9))
                Text("EasySession").font(.system(size:17,weight:.bold,design:.rounded))
            }.padding(.leading,7).padding(.bottom,21)
            nav("工作台","square.grid.2x2")
            nav("收藏","star")
            nav("迁移记录","arrow.triangle.branch")
            Text("Harness").font(.caption.bold()).foregroundStyle(Stone.muted).padding(.leading,10).padding(.top,20).padding(.bottom,4)
            ScrollView {LazyVStack(alignment:.leading,spacing:3){
                ForEach(data.tools.indices,id:\.self){i in tree(data.tools[i])}
            }.padding(.trailing,5)}
            if !projectSource.isEmpty {
                let chosen=ProjectScope(source:projectSource,paths:projectsPicked)
                if projectsPicked.isEmpty{
                    Text("选择项目").foregroundStyle(Stone.muted).frame(maxWidth:.infinity).padding(.vertical,10)
                }else{
                    BatchActions(rows:chosen.members(data.rows),scope:batchScope,projects:chosen,review:$review)
                }
            }else{
            Text("整理").font(.caption.bold()).foregroundStyle(Stone.muted).padding(.leading,10).padding(.top,20).padding(.bottom,4)
            nav("归档管理","archivebox")
            nav("废纸篓","trash")
            Spacer()
            }
            Divider()

            HStack{
                Button{data.settingsOpen=true}label:{Image(systemName:"gearshape").font(.system(size:15))}
                    .buttonStyle(.plain).help("设置").accessibilityLabel("设置").keyboardShortcut(",",modifiers:.command)
                ThemeMenu(choice:$data.theme)
                Spacer()
                Image(systemName:"lock").help("仅本机索引").accessibilityLabel("仅本机索引")
                Text("4.1.0")
            }.font(.caption).foregroundStyle(Stone.muted).padding(8)
        }.padding(.horizontal,14).padding(.vertical,22).frame(width:248).frost(0,material:true)
    }
    var layout:some View {
        HStack(spacing:0){
            sidebar
            Divider()
            VStack(alignment:.leading,spacing:16){
                HStack(spacing:14){
                    Text(current).font(.system(size:25,weight:.bold))
                    if !data.project.isEmpty {Image(systemName:"chevron.right").foregroundStyle(Stone.muted);Text(data.project.scopeName).font(.title3.bold()).lineLimit(1).help(data.project.scopeDetail)}
                    Spacer()
                    HStack {
                        if projectMode {
                            Menu {
                                Button("搜索当前项目") { focused=true }
                                Button("搜索工作台 · 标题与 ID") {let term=data.query;data.go("工作台");data.query=term;focused=true}
                            } label:{Image(systemName:"magnifyingglass")}.menuStyle(.borderlessButton).fixedSize().help("搜索范围")
                        } else { Image(systemName:"magnifyingglass") }
                        TextField(projectMode ? "搜索当前项目":(data.tools.contains{$0.s("src")==data.section} ? "搜索 "+current:"搜索项目、会话或 ID"),text:$data.query).textFieldStyle(.plain).focused($focused).onSubmit{openFirst()}
                        if data.query.isEmpty{Text("⌘ K").font(.caption)}
                        else{Button{data.query=""}label:{Image(systemName:"xmark.circle.fill")}.buttonStyle(.plain)}
                    }.foregroundStyle(Stone.muted).padding(9).frame(width:255).frost(8)
                    if data.busy{ProgressView().controlSize(.small)}
                    else{Button{data.load()}label:{Image(systemName:"arrow.clockwise")}.buttonStyle(.plain).keyboardShortcut("r").help("重新扫描")}
                }
                if !data.error.isEmpty {Text(data.error).foregroundStyle(.red)}
                if !data.feedback.isEmpty {Label(data.feedback,systemImage:"checkmark.circle").foregroundStyle(Stone.success)}
                if !data.syncStatus.isEmpty {SyncNotice(data:data)}
                if logs {logList} else {sessions}
            }.padding(.horizontal,26).padding(.top,22).padding(.bottom,10).frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.topLeading)
        }.background(Stone.canvas).frame(minWidth:980,minHeight:690).disabled(data.busy || data.restartingCodex)
        .task(id:searchKey){await findContent()}
        .onChange(of:batchScope){_,_ in pageSize=60;data.pending="";resetBatch()}
        .onChange(of:data.panel){_,open in if open {resetBatch()}}
        .onReceive(data.$rows){_ in if selecting || !projectSource.isEmpty {resetBatch()}}
        .onChange(of:data.demoTab){_,stage in
            guard data.shots else{return}
            if stage=="SelectVisible" {
                selecting=true
                selection=Set(filtered.map{$0.s("uid")})
            }
            if stage=="BatchClose" {resetBatch()}
            if stage=="BatchSelection" {
                if CommandLine.arguments.contains("--project-gallery"){
                    projectSource="Codex";projectsPicked=["/Demo/Atlas","/Demo/Orbit"]
                }else{
                    selecting=true
                    selection=["0","2","3"]
                }
            } else if stage=="BatchReview" {
                if CommandLine.arguments.contains("--project-gallery") {
                    let scope=ProjectScope(source:"Codex",paths:projectsPicked)
                    review=BatchPlan(trash:true,rows:scope.members(data.rows),scope:batchScope,projectScope:scope)
                    return
                }
                review=BatchPlan(trash:!CommandLine.arguments.contains("--batch-archive"),rows:filtered.filter{selection.contains($0.s("uid"))},scope:batchScope)
            }
        }
        .sheet(isPresented:$data.settingsOpen){ProjectSettings(data:data).preferredColorScheme(data.theme.scheme)}
        .sheet(item:$review){plan in
            BatchReview(plan:plan,data:data){applyBatch(plan)}.preferredColorScheme(data.theme.scheme)
        }
        .onChange(of:data.focus){_,_ in focused=true}

        .sheet(isPresented:$data.panel,onDismiss:{if data.dirty{data.dirty=false;data.load()}}){Inspector(data:data).preferredColorScheme(data.theme.scheme)}
    }
    var body:some View {
        layout.preferredColorScheme(data.theme.scheme)
    }
    var grouped:[Object] {data.rows.filter{data.group($0)}}
    @State private var result:SearchResult?
    var projectMode:Bool {(data.project.isScope || data.project.hasPrefix("repo:")) && !logs && !["废纸篓","归档管理"].contains(data.section)}
    var term:String {data.query.trimmingCharacters(in:.whitespacesAndNewlines)}
    var searchKey:SearchSnapshot? {
        guard projectMode,!term.isEmpty else{return nil}
        return SearchSnapshot(scope:[data.section,data.project,data.period,term],versions:scoped.map(PreviewSource.init))
    }
    var searching:Bool {searchKey != nil && result?.snapshot != searchKey}
    func findContent() async {
        result=nil
        guard let key=searchKey else{return}
        do {try await Task.sleep(for:.milliseconds(270))}catch{return}
        guard !Task.isCancelled,searchKey==key else{return}
        let rows=scoped.map{$0.filter{["src","cwd","path","id","uid","bucket","native","previewVersion","worktreeMain","outside","scopeKey","repositoryKey"].contains($0.key)}}
        let stop=SearchStop()
        let answer=await withTaskCancellationHandler {
            await ProjectSearch.shared.read(key,rows:rows,stop:stop)
        } onCancel:{stop.stop()}
        if !Task.isCancelled && key==searchKey {result=answer}
    }
    var scoped:[Object] {
        let cutoff=data.period=="全部时间" ? 0:Int(Date().timeIntervalSince1970)-(data.period=="近 7 天" ? 7:30)*86400
        return grouped.filter{$0.inProject(data.project) && $0.number("mtime")>=cutoff }.sorted{$0.number("mtime")>$1.number("mtime")}
    }
    var filtered:[Object] {
        guard let key=searchKey else{return scoped.filter{$0.matches(term)}}
        let matches=result?.snapshot==key ? result?.hits ?? [:] : [:]
        return scoped.filter{r in matches[r.s("uid")] != nil || ["title","id","shortTitle"].contains{r.s($0).localizedCaseInsensitiveContains(term)}}
    }
    func openFirst(){
        guard !selecting && projectSource.isEmpty else{return}
        if logs {if let r=data.receipts.first(where:{$0.matches(data.query)}) {data.showReceipt(r)}}
        else if let r=filtered.first,!r.yes("indexOnly"){data.select(r)}
    }
    func sessionNode(_ node:AgentTree.Node,list:[Object],match:String?)->some View{
        let uid=node.row.s("uid")
        return VStack(alignment:.leading,spacing:0){
            Entry(selecting:selecting && !node.context,selection:selection,toggle:{
                let shift=NSEvent.modifierFlags.contains(.shift)
                toggleSelection(uid,order:shift ? list.map{$0.s("uid")}:[],picked:&selection,anchor:&sessionAnchor,range:shift)
            },data:data,r:node.row,match:node.context ? "匹配的子代理":match)
            .disabled((selecting && node.context) || node.row.yes("indexOnly"))
            if node.count>0 {
                Button{
                    if !expandedAgents.insert(uid).inserted {expandedAgents.remove(uid)}
                }label:{
                    Label("子代理 · "+String(node.count),systemImage:node.open ? "chevron.down":"chevron.right")
                }.buttonStyle(.plain).font(.caption.weight(.medium)).foregroundStyle(Stone.muted)
                .disabled(selecting || !term.isEmpty).padding(.leading,56).padding(.bottom,9)
            }
        }.padding(.leading,CGFloat(min(node.level,6))*20)
    }
    var archiveControls:some View {
        HStack {
            Picker("来源",selection:$data.archiveFilter){
                Text("全部").tag("全部")
                Text("Codex").tag("Codex")
                Text("Antigravity App").tag("AG App")
                if data.hasLegacy {Text("旧版标记").tag("旧版标记")}
            }.labelsHidden().pickerStyle(.segmented).fixedSize().disabled(selecting)
             .onChange(of:data.archiveFilter){_,_ in data.clearNotice();data.project=""}
            if data.indexUnavailable {Text("Codex 列表不可用").foregroundStyle(Stone.waiting)}
            else if data.archiveFilter=="旧版标记"{Text("仅本地，可恢复显示").foregroundStyle(Stone.muted)}
            else if data.archiveFilter=="AG App"{Text("原生归档只读").foregroundStyle(Stone.muted)}
            Spacer()
        }.font(.callout)
    }
    var sessions:some View {
        let matches=filtered
        let tree=AgentTree(scope:scoped,matches:matches,query:!term.isEmpty,expanded:expandedAgents)
        let list=tree.selectable
        let active = searchKey != nil && result?.snapshot==searchKey ? result : nil
        let projects=Array(Set(grouped.map{$0.directory}.filter{!$0.isEmpty})).sorted()
        return VStack(alignment:.leading,spacing:13){
            if data.section=="工作台" && data.query.isEmpty {
                HStack{Text("Harness").font(.headline);Spacer();Text("可浏览会话数与近七日修改分布").font(.caption).foregroundStyle(Stone.muted)}
                GeometryReader { geometry in
                LazyVGrid(columns:Array(repeating:GridItem(.flexible(),spacing:12),count:geometry.size.width<816 ? 2:4),spacing:12){
                    ForEach(data.tools.indices,id:\.self){i in
                        let t=data.tools[i]
                        Button{data.go(t.s("src"))}label:{HarnessTile(tool:t,rows:data.rows)}.buttonStyle(.plain)
                    }
                }.background(GeometryReader{box in Color.clear.onAppear{tilesHeight=box.size.height}.onChange(of:box.size.height){_,h in tilesHeight=h}})
                }.frame(height:tilesHeight)
            } else if let t=data.tools.first(where:{$0.s("src")==data.section}){
                HStack(spacing:12){Badge(src:data.section);Text(t.yes("available") ? "已检测到本机入口":"未检测到入口，仍可读取已有转录");Divider().frame(height:16);Text(t.s("cap"));Spacer();Text("\(HarnessCounts(data.rows,data.section).projects) 个项目")}.foregroundStyle(Stone.muted).padding(.bottom,4)
            } else if data.section=="归档管理" {
                archiveControls
            }
            HStack{
                if !selecting {
                Text(term.isEmpty ? "会话":"匹配记录").font(.headline)
                Text(String(term.isEmpty ? tree.nodes.filter{$0.level==0}.count : matches.count)).font(.callout.monospacedDigit()).foregroundStyle(Stone.muted)
                if searching {ProgressView().controlSize(.small)}
                else if let active, active.skipped>0 {Text("\(active.skipped) 条需刷新").font(.caption).foregroundStyle(Stone.muted)}
                Spacer()
                }
                if selecting{
                    Button(selection.count==list.count ? "取消全选":"全选 \(list.count)"){
                        selection=selection.count==list.count ? []:Set(list.map{$0.s("uid")})
                        sessionAnchor=nil
                    }.help("仅选择已展开的匹配会话").buttonStyle(.plain).foregroundStyle(Color.blue)
                    Spacer()
                    Button("完成"){resetBatch()}.buttonStyle(StoneButton(primary:true)).keyboardShortcut(.cancelAction)
                }else if projectSource.isEmpty {
                    Button{
                        if ["归档管理","废纸篓"].contains(data.section) {
                            expandedAgents.formUnion(scoped.map{$0.s("treeParent")}.filter{!$0.isEmpty})
                        }
                        selecting=true
                    }label:{Label("选择",systemImage:"checkmark.circle")}
                        .buttonStyle(StoneButton()).disabled(list.isEmpty || searching).accessibilityLabel("选择会话")
                }
                if !selecting {
                Menu{
                    Button("所有项目"){data.clearNotice();data.project=""}
                    ForEach(HarnessCounts(data.rows,data.section).sections.filter{$0.linked},id:\.key){repo in
                        Button(repo.root.scopeDetail+" · 全部工作区"){data.pick(data.section,repo.key)}
                    }
                    ForEach(projects,id:\.self){p in Button(p.scopeDetail){data.clearNotice();data.project=p; if let repo=HarnessCounts(data.rows,data.section).sections.first(where:{$0.linked && $0.paths.contains(p)}){data.expandedRepos.insert(data.section+repo.key)}}}
                }label:{Label(data.project.isEmpty ? "所有项目":data.project.scopeName,systemImage:"folder")}.menuStyle(.borderlessButton).padding(.horizontal,9).padding(.vertical,5).frost(8).frame(maxWidth:190)
                Picker("",selection:$data.period){ForEach(["全部时间","近 7 天","近 30 天"],id:\.self){Text($0)}}.labelsHidden().pickerStyle(.menu).buttonStyle(.borderless).frame(width:105)
                }
            }.padding(.top,5)
            if list.isEmpty && searching {Spacer()} else if list.isEmpty {empty}
            else {
                ScrollView{
                    LazyVStack(spacing:0){
                        ForEach(tree.nodes.indices.prefix(pageSize),id:\.self){i in
                            sessionNode(tree.nodes[i],list:list,match:active?.hits[tree.nodes[i].row.s("uid")])
                            Divider().padding(.leading,60)
                        }
                    if tree.nodes.count>pageSize {Button("再显示 60 条"){pageSize+=60}.buttonStyle(StoneButton()).padding(10)}
                    }.padding(6)
                }.frost(15).clipShape(RoundedRectangle(cornerRadius:15)).id(data.section+data.query+data.period+data.project)
            }
            if selecting && !selection.isEmpty {
                BatchActions(rows:list.filter{selection.contains($0.s("uid"))},scope:batchScope,all:selection.count==list.count,review:$review)
            }
        }
    }
    var empty:some View {
        ContentUnavailableView(data.busy ? "正在扫描本机…":"没有匹配的记录",systemImage:"tray",description:Text("调整搜索或筛选条件，或按 ⌘R 刷新。"))
    }
    var logList:some View {
        let list=data.receipts.filter{$0.matches(data.query)}
        return ScrollView {
            if list.isEmpty{empty}
            ForEach(list.indices,id:\.self){i in
                let r=list[i]
                Button{data.showReceipt(r)}label:{
                    HStack(spacing:12){
                        Badge(src:r.s("src"));Image(systemName:"arrow.right").foregroundStyle(Stone.muted);Badge(src:r.s("target"))
                        VStack(alignment:.leading,spacing:4){Text(r.folder).font(.headline);Text(r.s("src")+" → "+r.s("target")+"   "+r.s("date")).foregroundStyle(Stone.muted)}
                        Spacer();Text(r.s("state")).foregroundStyle(r.s("state")=="已回读" ? Stone.success : r.s("state").contains("待") ? Stone.waiting : Stone.muted);Image(systemName:"chevron.right")
                    }.padding(14).frost(12)
                }.buttonStyle(.plain)
            }
        }
    }
}
struct Quick:View {
    @ObservedObject var data:Store
    let open:()->Void
    @State var query=""
    @State var src=""
    @FocusState var focus:Bool
    var body:some View {
        let rows=data.quick(query,src)
        return VStack(alignment:.leading,spacing:13){
            HStack{
                Label("EasySession",systemImage:"arrow.left.arrow.right").font(.headline)
                Spacer()
                Button{data.load()}label:{Image(systemName:"arrow.clockwise")}.buttonStyle(.plain).help("刷新")
                Button("打开工作台"){open();data.go("工作台")}.controlSize(.small).buttonStyle(StoneButton())
            }
            HStack{
                Image(systemName:"magnifyingglass")
                TextField("快捷搜索",text:$query).textFieldStyle(.plain).focused($focus).onSubmit{if let r=rows.first{open();data.select(r)}}
                Menu(src.isEmpty ? "全部":src){
                    Button("全部"){src=""}
                    ForEach(data.tools.indices,id:\.self){i in let s=data.tools[i].s("src");Button(s){src=s}}
                }.menuStyle(.borderlessButton).fixedSize()
            }.padding(7).frost(8)
            if rows.isEmpty{Text(data.busy ? "正在扫描…":"没有匹配结果").foregroundStyle(Stone.muted)}
            ForEach(rows.indices,id:\.self){i in
                let r=rows[i]
                HStack(spacing:9){
                    Button{open();data.select(r)}label:{
                        HStack{
                            Badge(src:r.s("src"),size:30)
                            VStack(alignment:.leading,spacing:2){Text(r.displayTitle).lineLimit(1);HStack(spacing:4){OrcaBadge(row:r);Text(r.folder).font(.caption).lineLimit(1).foregroundStyle(Stone.muted)}}
                            Spacer(minLength:1)
                        }.contentShape(Rectangle())
                    }.buttonStyle(.plain).help("迁移预览")
                    Button{open();data.resume(r)}label:{Image(systemName:"arrow.up.forward.square")}.buttonStyle(.plain).help(r.s("src")=="AG App" ? "打开应用":"继续原会话")
                    if r.number("agentDepth")==0 { Menu{
                        ForEach(data.destinations.filter{$0 != r.s("src")},id:\.self){dest in MigrationButton(destination:dest){open();data.select(r,dest)}}
                    }label:{Image(systemName:"arrow.triangle.branch")}.menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize() }
                }
            }
            Divider()
            HStack{Text("最近修改").foregroundStyle(Stone.muted);Spacer();Button("退出"){NSApp.terminate(nil)}.buttonStyle(.plain)}.font(.caption)
        }.padding(17).frame(width:380).frost(12,material:true).disabled(data.busy || data.panel).onAppear{focus=true}.preferredColorScheme(data.theme.scheme)
    }
}
@main @MainActor final class Relay:NSObject,NSApplicationDelegate {
    static func main(){
        let app=NSApplication.shared
        let delegate=Relay()
        app.delegate=delegate
        app.setActivationPolicy(.regular)
        withExtendedLifetime(delegate){app.run()}
    }
    let data=Store()
    var window:NSWindow!
    var status:NSStatusItem!
    let popup=NSPopover()
    func applicationShouldTerminateAfterLastWindowClosed(_ sender:NSApplication)->Bool{false}
    func applicationShouldHandleReopen(_ sender:NSApplication,hasVisibleWindows flag:Bool)->Bool{show();return true}
    @objc func show(){popup.performClose(nil);NSApp.activate(ignoringOtherApps:true);window.makeKeyAndOrderFront(nil)}
    @objc func toggle(){
        if popup.isShown {popup.performClose(nil);return}
        if data.panel {show();return}
        popup.appearance=NSApp.appearance
        if let b=status.button {popup.show(relativeTo:b.bounds,of:b,preferredEdge:.minY);popup.contentViewController?.view.window?.makeKey()}
    }
    @objc func search(){show();data.focus.toggle()}
    @objc func reload(){if !data.panel && !data.busy{data.load()}}
    func setupMenu(){
        let menu=NSMenu()
        func group(_ title:String)->NSMenu{
            let item=NSMenuItem();menu.addItem(item)
            let m=NSMenu(title:title);item.submenu=m;return m
        }
        let app=group("EasySession")
        app.addItem(withTitle:"显示主窗口",action:#selector(show),keyEquivalent:"1").target=self
        app.addItem(withTitle:"关闭窗口",action:#selector(NSWindow.performClose(_:)),keyEquivalent:"w")
        app.addItem(withTitle:"退出 EasySession",action:#selector(NSApplication.terminate(_:)),keyEquivalent:"q")
        let edit=group("编辑")
        for (title,key,action) in [("撤销","z","undo:"),("剪切","x","cut:"),("复制","c","copy:"),("粘贴","v","paste:"),("全选","a","selectAll:")] {
            edit.addItem(withTitle:title,action:NSSelectorFromString(action),keyEquivalent:key)
        }
        edit.addItem(withTitle:"搜索会话",action:#selector(search),keyEquivalent:"k").target=self
        edit.addItem(withTitle:"刷新",action:#selector(reload),keyEquivalent:"r").target=self
        NSApp.mainMenu=menu
    }
    func applicationDidFinishLaunching(_ notification:Notification){
        data.theme.apply()
        setupMenu()
        status=NSStatusBar.system.statusItem(withLength:NSStatusItem.squareLength)
        status.button?.image=NSImage(systemSymbolName:"arrow.left.arrow.right.square",accessibilityDescription:"EasySession")
        status.button?.target=self;status.button?.action=#selector(toggle)
        status.button?.toolTip="EasySession · 快捷搜索"
        popup.behavior = .transient
        popup.contentViewController=NSHostingController(rootView:Quick(data:data,open:{[weak self] in self?.show()}).tint(accent))
        window=NSWindow(contentRect:NSRect(x:0,y:0,width:1190,height:780),styleMask:[.titled,.closable,.miniaturizable,.resizable],backing:.buffered,defer:false)
        window.title="EasySession"
        window.isReleasedWhenClosed=false
        window.contentView=NSHostingView(rootView:Studio(data:data).tint(accent))
        window.center()
        show()
        if data.shots {gallery();return}
        if CommandLine.arguments.contains("--smoke") {
            let fake:Object=["src":"Codex","title":"LocalSearch","bucket":"active","id":"demo"]
            data.rows=[fake]
            guard data.quick("search","Codex").count==1,data.quick("search","agy").isEmpty,status.button?.image != nil,status.button?.action==#selector(toggle),popup.contentViewController != nil else {NSApp.terminate(nil);return}
            data.rows=[]
            data.smoke()
        } else {data.load()}
    }
    func capture(_ v:NSView,_ name:String){
        v.layoutSubtreeIfNeeded()
        guard let rep=v.bitmapImageRepForCachingDisplay(in:v.bounds) else{return}
        v.cacheDisplay(in:v.bounds,to:rep)
        try? rep.representation(using:.png,properties:[:])?.write(to:URL(fileURLWithPath:FileManager.default.currentDirectoryPath+"/previews/"+name+".png"))
    }
    func searchGallery(){
        let folder=FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        do {
            try FileManager.default.createDirectory(at:folder,withIntermediateDirectories:true)
            let source="AG App", cwd="/Demo/Atlas"
            let samples=[
                ["索引服务", #"{"type":"USER_INPUT","content":"索引如何更新？"}"#, #"{"type":"PLANNER_RESPONSE","content":"决定采用增量更新，索引按文件版本失效。"}"#],
                ["核对索引", #"{"type":"PLANNER_RESPONSE","content":"已核对索引版本。缓存仅用于本地搜索。","tool_calls":[{"name":"read_file"}]}"#, #"{"type":"GENERIC","content":"ignored"}"#, #"{"type":"PLANNER_RESPONSE","content":"验证完成，同名目录已隔离。"}"#],
                ["回归范围", #"{"type":"USER_INPUT","content":"请验证缓存过期后能否读到新版本。"}"#, #"{"type":"USER_INPUT","content":"继续测试"}"#],
                ["接口联调", #"{"type":"GENERIC","content":"缓存"}"#]
            ]
            var rows=[Object]()
            for (index,sample) in samples.enumerated(){
                let file=folder.appendingPathComponent(String(index)+".jsonl")
                try sample.dropFirst().joined(separator:"\n").write(to:file,atomically:true,encoding:.utf8)
                var row:Object=["src":source,"id":String(index),"uid":source+"/"+String(index),"path":file.path,"title":sample[0],"cwd":cwd,"previewVersion":HistoryLoader.version(file.path) ?? "","bucket":"active","mtime":Int(Date().timeIntervalSince1970)-3600*index]
                if index==1{row["agentName"]="Scout";row["agentDepth"]=1;row["agentStatus"]="COMPLETED";row["parentID"]="0";row["treeParent"]="AG App/0"}
                rows.append(row)
            }
            data.rows=rows
            data.pick(source,cwd)
            data.theme = .light
            DispatchQueue.main.asyncAfter(deadline:.now()+1.5){
                self.capture(self.window.contentView!,"AgentTree")
                self.data.query="缓存"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+4){
                self.capture(self.window.contentView!,"ProjectSearch")
                self.data.theme = .dark
                self.data.select(self.data.rows[1])
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+7){
                if let view=self.window.attachedSheet?.contentView{self.capture(view,"AgentPreview")}
                if let domain=AppTheme.galleryDomain {AppTheme.preferences?.removePersistentDomain(forName:domain)}
                self.data.panel=false
                try? FileManager.default.removeItem(at:folder)
                DispatchQueue.main.asyncAfter(deadline:.now()+0.8){NSApp.terminate(nil)}
            }
        } catch {NSApp.terminate(nil)}
    }
    func gallery(){
        let names=["Codex","Claude","AG App","agy"]
        let labels=["Codex","Claude Code","Antigravity App","Antigravity CLI"]
        let icons=["terminal.fill","asterisk","triangle.fill","chevron.left.forwardslash.chevron.right"]
        let caps=["原生线程","兼容会话","新会话转交","新会话接续"]
        data.tools=names.indices.map{i in ["src":names[i],"name":labels[i],"icon":icons[i],"available":true,"cap":caps[i],"target":true] as Object}
        let titles=["为索引器补上断点续传","Review the menu bar search flow","迁移记录去重与回滚测试","对齐 SwiftUI 深色模式的对比度","Trace slow requests in the local API","给 Markdown 预览增加代码高亮","优化项目切换时的缓存失效","Check event ordering after compaction"]
        for i in 0..<68 {
            let src=names[(i+i/7)%4]
            let when=Int(Date().timeIntervalSince1970)-i*i*134
            data.rows.append(["src":src,"uid":String(i),"id":UUID().uuidString,"title":titles[i%8],"bucket":"active","mtime":when,"cwd":"/Demo/"+["Atlas","Orbit","EasySession","Workbench","Northwind"][i%5],"star":i%5==1 ? 1:0])
        }
        data.rows[3]["orca"]=true // Synthetic gallery provenance
        data.rows[4]["cwd"]="/Archive/Atlas"
        data.rows[7]["cwd"]=""
        if CommandLine.arguments.contains("--worktree-gallery"),let suite=AppTheme.galleryDomain {
            let examples=[("Claude","核对搜索结果","/Worktrees/Aurora"),("Claude","验证数据导入","/Worktrees/Aurora"),
                          ("Claude","更新构建说明","/Demo/Atlas"),("Claude","检查单元测试","/Worktrees/Quartz"),
                          ("Claude","核对依赖版本","/Other/Atlas"),("Codex","整理导航样式","/Demo/Orbit")]
            data.rows=examples.enumerated().map {i,item in
                ["uid":String(i),"id":UUID().uuidString,"src":item.0,"title":item.1,"cwd":item.2,
                 "bucket":"active","mtime":Int(Date().timeIntervalSince1970)-i*1000,
                 "worktreeMain":item.2.hasPrefix("/Worktrees/") ? "/Demo/Atlas":"","orcaWorkspace":i<2] as Object
            }
            data.pick("Claude","repo:/Demo/Atlas")
            data.theme = .light
            DispatchQueue.main.asyncAfter(deadline:.now()+1.2){
                self.capture(self.window.contentView!,"Repository")
                self.data.theme = .dark
                self.data.pick("Claude","/Worktrees/Aurora")
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+2.6){
                self.capture(self.window.contentView!,"Worktree")
                self.data.theme = .light
                self.data.pick("Codex","")
                self.data.reportSync(["syncResults":[["uid":"0","ok":true,"desktopChanged":true,"desktopListed":true,"project":"removed"] as Object]])
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+3.9){
                self.capture(self.window.contentView!,"Refresh")
                self.data.demoTab="RefreshGuide"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+5.1){
                if let view=NSApp.windows.first(where:{$0.isVisible && $0.frame.width>250 && $0.frame.width<375 && $0.frame.height<235})?.contentView {self.capture(view,"Guide")}
                AppTheme.preferences?.removePersistentDomain(forName:suite)
                NSApp.terminate(nil)
            }
            return
        }
        if CommandLine.arguments.contains("--orca-gallery"),let suite=AppTheme.galleryDomain {
            let examples=[("Claude","整理索引任务","/Demo/Atlas"),("Claude","整理索引任务","/Demo/Atlas"),
                          ("Codex","检查合并结果","/Demo/Orbit"),("agy","审核测试覆盖","/Demo/Harbor"),
                          ("AG App","复查预览布局","/Demo/Atlas"),("Claude","核对依赖版本","/Other/Atlas")]
            data.rows=examples.enumerated().map {i,item in
                ["uid":String(i),"id":UUID().uuidString,"src":item.0,"title":item.1,"cwd":item.2,
                 "bucket":"active","mtime":Int(Date().timeIntervalSince1970)-i*1000,
                 "orca":i==2 || i==3,"orcaWorkspace":i==0 || i==1 || i==4,"star":1] as Object
            }
            data.go("收藏")
            data.theme = .light
            DispatchQueue.main.asyncAfter(deadline:.now()+1.2){
                self.capture(self.window.contentView!,"Provenance")
                self.data.theme = .dark
                self.data.pick("Claude","/Demo/Atlas")
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+2.6){
                self.capture(self.window.contentView!,"Worktree")
                AppTheme.preferences?.removePersistentDomain(forName:suite)
                NSApp.terminate(nil)
            }
            return
        }
        if CommandLine.arguments.contains("--management-gallery"),let suite=AppTheme.galleryDomain {
            data.theme = .light
            for i in data.rows.indices {
                var row=data.rows[i]
                if i<32 {
                    row["src"]="AG App";row["outside"]=i>=25
                    row["cwd"]=i>=25 ? "":"/Demo/"+["Atlas","Nova","Orion","Pulse","Widget"][i%5]
                }else if i<36{
                    row["src"]=i<34 ? "Codex":"AG App"
                    if i==33{row["bucket"]="trash"}
                    row["native"]=i<34;row["codexVisible"]=i<34;row["archiveGroup"]=i>=34
                }else{row["bucket"]=i<39 ? "trash":"dismissed"
                    if i==36 || i==37 {row["src"]="Claude";row["claudeStored"]=i==36}
                }
                data.rows[i]=row
            }
            data.go("AG App")
            DispatchQueue.main.asyncAfter(deadline:.now()+1.3){
                self.capture(self.window.contentView!,"Counts")
                self.data.go("归档管理")
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+2.0){self.data.organize(self.data.rows[32],"trash")}
            DispatchQueue.main.asyncAfter(deadline:.now()+2.65){
                if let view=NSApp.windows.first(where:{$0.isVisible && $0.frame.width>250 && $0.frame.width<340 && $0.frame.height<220})?.contentView {self.capture(view,"Single")}
                self.data.pending=""
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+3.0){self.data.organize(self.data.rows[33],"deleteCodexArchive")}
            DispatchQueue.main.asyncAfter(deadline:.now()+3.6){
                if let view=NSApp.windows.first(where:{$0.isVisible && $0.frame.width>250 && $0.frame.width<340 && $0.frame.height<260})?.contentView {self.capture(view,"Permanent")}
                self.data.pending=""
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+4.0){self.data.demoTab="SelectVisible"}
            DispatchQueue.main.asyncAfter(deadline:.now()+4.8){
                self.capture(self.window.contentView!,"Archive")
                self.data.demoTab="BatchClose";self.data.go("废纸篓");self.data.theme = .dark
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+5.6){self.data.demoTab="SelectVisible"}
            DispatchQueue.main.asyncAfter(deadline:.now()+6.3){
                self.capture(self.window.contentView!,"Trash")
                self.data.demoTab="BatchReview"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+7.3){
                if let view=self.window.attachedSheet?.contentView{self.capture(view,"Confirm")}
                self.data.demoTab="BatchFinal"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+8.2){
                if let view=NSApp.windows.first(where:{$0.isVisible && $0.frame.width>250 && $0.frame.width<330 && $0.frame.height<220})?.contentView {self.capture(view,"Final")}
                self.data.demoTab="BatchDismiss"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+8.9){
                self.data.demoTab="BatchClose"
                AppTheme.preferences?.removePersistentDomain(forName:suite)
                DispatchQueue.main.asyncAfter(deadline:.now()+2.6){NSApp.terminate(nil)}
            }
            return
        }
        if CommandLine.arguments.contains("--archive-gallery"),let suite=AppTheme.galleryDomain {
            let restore=CommandLine.arguments.contains("--verify-pref")
            guard data.removeEmpty != restore else {NSApp.terminate(nil);return}
            data.removeEmpty=restore
            data.theme = restore ? .dark : .light
            data.rows=Array(data.rows.prefix(2))
            for i in data.rows.indices {
                data.rows[i].merge(["bucket":"trash","src":"Codex","native":true,"owned":true,"cwd":"/Demo/Atlas"]){_,v in v}
            }
            data.go("废纸篓")
            data.reportSync(["syncResults":[["ok":true,"project":"removed"] as Object]])
            DispatchQueue.main.asyncAfter(deadline:.now()+1.5){
                self.capture(self.window.contentView!,restore ? "SyncDark":"Sync")
                if restore {AppTheme.preferences?.removePersistentDomain(forName:suite)}
                NSApp.terminate(nil)
            }
            return
        }
        if CommandLine.arguments.contains("--settings-gallery"){
            data.theme = .light
            DispatchQueue.main.asyncAfter(deadline:.now()+0.6){self.data.settingsOpen=true}
            DispatchQueue.main.asyncAfter(deadline:.now()+2){
                if let sheet=self.window.attachedSheet?.contentView {self.capture(sheet,"Settings")}
                self.data.removeEmpty=false
                self.data.theme = .dark
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+3){
                if let sheet=self.window.attachedSheet?.contentView {self.capture(sheet,"SettingsDark")}
                self.data.settingsOpen=false
                if let domain=AppTheme.galleryDomain {AppTheme.preferences?.removePersistentDomain(forName:domain)}
                DispatchQueue.main.asyncAfter(deadline:.now()+0.7){NSApp.terminate(nil)}
            }
            return
        }
        if CommandLine.arguments.contains("--search-gallery"){
            searchGallery()
            return
        }
        if CommandLine.arguments.contains("--batch-gallery") {
            if CommandLine.arguments.contains("--project-gallery"){data.pick("Codex","")}
            data.theme=CommandLine.arguments.contains("--gallery-light") ? .light:.dark
            DispatchQueue.main.asyncAfter(deadline:.now()+0.65){
                self.capture(self.window.contentView!,"Batch-Start")
                self.data.demoTab="BatchSelection"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+1.5){
                self.capture(self.window.contentView!,"Batch-Select")
                self.data.demoTab="BatchReview"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+2.5){
                if let sheet=self.window.attachedSheet?.contentView {self.capture(sheet,"Batch-Review")}
                self.data.demoTab="BatchFinal"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+3.45){
                if let view=NSApp.windows.first(where:{$0.isVisible && $0.frame.width>250 && $0.frame.width<330 && $0.frame.height<220})?.contentView {self.capture(view,"Batch-Final")}
                self.data.demoTab="BatchDismiss"
            }
            DispatchQueue.main.asyncAfter(deadline:.now()+4.1){
                if let domain=AppTheme.galleryDomain {AppTheme.preferences?.removePersistentDomain(forName:domain)}
                self.data.demoTab="BatchClose"
                DispatchQueue.main.asyncAfter(deadline:.now()+0.75){NSApp.terminate(nil)}
            }
            return
        }
        print("gallery launch theme",data.theme.rawValue)
        data.theme = .system
        DispatchQueue.main.asyncAfter(deadline:.now()+0.35){
            self.capture(self.window.contentView!,"theme-system")
            self.data.theme = .light
        }
        DispatchQueue.main.asyncAfter(deadline:.now()+1){
            self.capture(self.window.contentView!,"workspace")
            self.toggle()
            DispatchQueue.main.asyncAfter(deadline:.now()+1){
                if self.popup.isShown,let view=self.popup.contentViewController?.view {self.capture(view,"quick")}
                self.popup.performClose(nil)
                self.data.theme = CommandLine.arguments.contains("--gallery-light") ? .light : .dark
                self.data.pick("Codex","/Demo/Atlas")
                DispatchQueue.main.asyncAfter(deadline:.now()+1){
                    self.capture(self.window.contentView!,"sessions")
                    self.toggle()
                    DispatchQueue.main.asyncAfter(deadline:.now()+0.45){
                        if self.popup.isShown,let view=self.popup.contentViewController?.view {self.capture(view,"quick-dark")}
                        self.popup.performClose(nil)
                    }
                    DispatchQueue.main.asyncAfter(deadline:.now()+0.8){
                    self.data.row=self.data.rows[0]
                    self.data.target="Claude"
                    self.data.plan=self.fixture()
                    self.data.step=0
                    self.data.panel=true
                    self.captureStep(0)
                    }
                }
            }
        }
    }
    func fixture()->Object {
        let turns:[Object]=[
            ["input":"给项目索引器加上断点续传。希望在导入 5 万条记录的过程中退出应用，重启后能从上次提交的位置继续。","messages":3,"calls":7,"results":7,"elapsed":42.6,"time":"2026-12-29 10:03:25","files":["Indexer.swift","Checkpoint.swift"],"output":["已保存偏移量。"]],
            ["input":"把路径和最后一条记录的 ID 一起保存。恢复时先验证文件有没有变化，避免重复写入。","messages":2,"calls":5,"results":5,"elapsed":28.4,"time":"2026-12-29 10:10:46","files":["Checkpoint.swift","IndexTests.swift"],"output":["验证逻辑已补充。"]],
            ["input":"再加一个崩溃后恢复的回归测试。","messages":1,"calls":2,"elapsed":11.2,"time":"2026-12-29 10:12:15"]]
        let fields=["标题":"索引器断点续传与恢复测试","目标":"应用重启后从上一次成功提交继续。","进展":"已保存工作区路径和最后记录 ID，恢复前核对源文件。","决策":"只保留已提交的偏移量。","改动":"Indexer.swift、Checkpoint.swift、IndexTests.swift","待办":"验证崩溃后重启是否会产生重复记录。","下一步":"添加崩溃恢复回归测试。"]
        var sample=[[String]]()
        for i in 1...19 {
            sample.append(["user","检查第 \(i) 批的导入进度，重启时是否需要回退？"])
            sample.append(["assistant","已核对检查点。"])
        }
        sample.append(["user","## 断点续传\n- 保留 `offset` 和文件 ID\n- 增加崩溃后的回归测试"])
        sample.append(["assistant","| 用例 | 结果 |\n| --- | --- |\n| 恢复 | 通过 |\n| 去重 | 通过 |\n```swift\nlet next = checkpoint.offset + 1\n```"])
        let events:[Object]=[
            ["kind":"call","label":"工具 · Read · Indexer.swift · 已返回 · COUNT=39","seq":1,"index":38,"round":19,"resultSeq":2,"ref":"read_01","action":["type":"read"],"native":true,"eligible":true],
            ["kind":"call","label":"工具 · Edit · IndexTests.swift · 失败","seq":3,"index":38,"round":19,"resultSeq":4,"ref":"edit_02","eligible":true],
            ["kind":"visible","label":"公开摘要 · 已确认仅在事务提交后保存偏移量。","seq":5,"index":38,"round":19,"eligible":true],
            ["kind":"observation","label":"未关联观察","seq":6,"index":38,"round":19,"eligible":false]]
        let packet:Object=["events":events,"caps":["Codex Desktop":"原生轨迹 · 其余留在本机"]]
        return ["projectAvailable":true,"destinationRoots":["Codex":"~/.codex/sessions"],"plans":["Codex":["mode":"FULL","estimated":true]],"packet":packet,"desktop":true,"timeline":turns,"local":fields,"items":sample,"total":40]
    }
    func captureStep(_ i:Int){
        let names=["timeline","target","review","events","progress","result","summary-needed","summary","consent","project-missing"]
        DispatchQueue.main.asyncAfter(deadline:.now()+0.85){
            if let sheet=self.window.attachedSheet,let view=(sheet.attachedSheet ?? sheet).contentView {self.capture(view,names[i])}
            if i==9{
                if CommandLine.arguments.contains("--clear-gallery-theme"),let domain=AppTheme.galleryDomain{
                    AppTheme.preferences?.removePersistentDomain(forName:domain)
                }
                self.data.panel=false
                DispatchQueue.main.asyncAfter(deadline:.now()+0.75){NSApp.terminate(nil)}
                return
            }
            if i==0 {self.data.step=1;self.data.row=self.data.rows[2];self.data.row["path"]="/Demo/History/transcript.jsonl";self.data.sourceFolder=self.data.row.s("cwd");self.data.target="Codex"}
            if i==1 {self.data.step=2}
            if i==2 {self.data.demoTab="Events"}
            if i==3 {self.data.demoTab="CloseEvents";self.data.step=3;self.data.busy=true;self.data.stages=["检查项目与源版本","检查工作目录","登记桌面项目","转换已选择的消息","导入 Codex 历史"]}
            if i==4 {
                self.data.busy=false;self.data.step=4
                self.data.receipt=["src":"AG App","target":"Claude","cwd":"/Demo/EasySession","command":"claude --resume demo","nativeTitle":true,"suggestedTitle":"【from Antigravity App】 测试任务","state":"已回读","path":"/Demo/History/example.jsonl"]
            }
            if i==5 {
                self.data.receipt=[:];self.data.step=2
                self.data.target="agy";self.data.plan["plans"]=["agy":["mode":"REVIEW","requiresReview":true,"evidence":"示例：恢复后核对偏移量。"]]
            }
            if i==6 {
                self.data.options=["engines":["Codex":true,"Claude":true,"agy":true],"evidence":"示例：恢复后核对偏移量。"]
                self.data.enterSummary()
            }
            if i==7 {self.data.demoTab="ConfirmSummary"}
            if i==8 {
                self.data.demoTab="CloseSummary"
                DispatchQueue.main.asyncAfter(deadline:.now()+0.35){
                    self.data.resetSummary();self.data.plan["projectAvailable"]=false;self.data.step=1
                }
            }
            self.captureStep(i+1)
        }
    }
}
