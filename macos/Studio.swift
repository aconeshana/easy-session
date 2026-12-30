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

struct HarnessTile:View {
    let tool:Object
    let rows:[Object]
    @State private var hover=false
    var body:some View {
        let src=tool.s("src")
        let color=tone(src)
        let active=rows.filter{$0.s("src")==src && $0.s("bucket")=="active" && !$0.yes("native")}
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
struct Entry:View {
    @ObservedObject var data:Store
    let r:Object
    @State private var hover=false
    @State private var loaded: ListPreview?
    @State private var showingInput = false
    private var source: PreviewSource { PreviewSource(r) }
    private var preview: ListPreview? { loaded?.source == source ? loaded : nil }
    var src:String {r.s("src")}
    var body:some View {
        HStack(spacing:12){
            Button{data.select(r, initial:preview)}label:{
                HStack(spacing:12){
                    Badge(src:src)
                    VStack(alignment:.leading,spacing:5){
                        Text(r.displayTitle).lineLimit(1).font(.system(size:14,weight:.medium))
                        if let preview, !preview.subtitle.isEmpty {
                            Text(verbatim: preview.subtitle)
                                .font(.callout).foregroundStyle(Stone.muted).lineLimit(1)
                                .help(String(preview.full.prefix(1000)))
                        }
                        HStack(spacing:6){
                            if let preview {
                                Text("\(preview.turns) 轮").monospacedDigit().fixedSize()
                                    .padding(.horizontal, 6).padding(.vertical, 1)
                                    .background(Stone.ink.opacity(0.1),in:RoundedRectangle(cornerRadius:5))
                            }
                            if r.yes("stale"){Text("摘要已过期").foregroundStyle(.orange)};Text(src).fontWeight(.medium).foregroundStyle(tone(src))
                            Image(systemName:"folder")
                            Text(r.folder).lineLimit(1).truncationMode(.middle).help(r.s("cwd"))
                            if r.yes("native"){Text("Codex 已归档")}
                        }.font(.caption).foregroundStyle(Stone.muted)
                    }
                    Spacer(minLength:4)
                    Text(r.date.formatted(.relative(presentation:.numeric))).font(.caption).foregroundStyle(Stone.muted)
                }.contentShape(Rectangle())
            }.buttonStyle(.plain)
            Button{data.organize(r,"star")}label:{Image(systemName:r.number("star")==1 ? "star.fill":"star").foregroundStyle(r.number("star")==1 ? Color.orange:Color.secondary)}.buttonStyle(.plain).help("切换收藏")
            Menu {destinations} label:{Label("迁移",systemImage:"arrow.triangle.swap").foregroundStyle(accent)}.menuStyle(.borderlessButton).fixedSize().padding(.horizontal,9).padding(.vertical,5).frost(8,hover:hover).help("选择目标工具")
            Menu {actions}label:{Image(systemName:"ellipsis.circle")}.menuIndicator(.hidden).menuStyle(.borderlessButton).fixedSize().help("管理会话")
        }.padding(.horizontal,12).frame(height:80).background(hover ? accent.opacity(0.07):Color.clear,in:RoundedRectangle(cornerRadius:10)).contentShape(Rectangle()).onHover{hover=$0}.contextMenu{actions}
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
        Menu("迁移到"){destinations}
        if !r.yes("native"){
            Button(src=="AG App" ? "打开 Antigravity（手选会话）":"继续原会话…"){data.resume(r)}
        }
        Button("在 Finder 中显示转录"){NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath:r.s("path"))])}
        Divider()
        if r.s("bucket")=="active" {
            Button("本地归档"){data.organize(r,"archive")}
        } else {Button("恢复到本地会话库"){data.organize(r,"restore")}}
        if r.s("bucket") != "trash" {Button("移入本地废纸篓…",role:.destructive){data.organize(r,"trash")}}
        Divider()
        if r.yes("owned"){
            Button(r.yes("native") ? "在 Codex 恢复副本…":"在 Codex 归档副本…"){data.organize(r,r.yes("native") ? "nativeRestore":"nativeArchive")}
        } else {Text(src=="Codex" ? "仅导入副本支持原生归档":"原始记录只读，请在源工具管理")}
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
        let paths=data.projects(src)
        return VStack(alignment:.leading,spacing:2){
            Button{
                if open && data.section==src{data.expandedSources.remove(src)}
                else{data.go(src)}
            }label:{
                HStack(spacing:8){
                    Image(systemName:open ? "chevron.down":"chevron.right").font(.caption2).frame(width:10)
                    Badge(src:src,size:21)
                    Text(t.s("name")).fontWeight(.medium)
                    Spacer()
                    Text(String(paths.count)).foregroundStyle(Stone.muted).font(.caption.monospacedDigit())
                }.padding(.horizontal,8).frame(height:33).contentShape(Rectangle())
            }.buttonStyle(.plain)
            if open {
                projectLink(src,"","全部会话",paths.reduce(0){$0+$1.1},false)
                ForEach(paths.indices,id:\.self){i in
                    let path=paths[i].0
                    let name=(path as NSString).lastPathComponent
                    let duplicate=paths.filter{($0.0 as NSString).lastPathComponent==name}.count>1
                    projectLink(src,path,name,paths[i].1,duplicate)
                }
            }
        }
    }
    func projectLink(_ src:String,_ key:String,_ label:String,_ count:Int,_ detail:Bool)->some View{
        let active=data.section==src && data.project==key
        return Button{data.pick(src,key)}label:{
            HStack(spacing:8){
                Image(systemName:key.isEmpty ? "list.bullet":key=="未归属" ? "tray":"folder").foregroundStyle(active ? accent:Color.secondary)
                VStack(alignment:.leading,spacing:2){
                    Text(label).lineLimit(1).truncationMode(.middle)
                    if detail{Text((key as NSString).deletingLastPathComponent).font(.caption2).foregroundStyle(Stone.muted).lineLimit(1).truncationMode(.middle)}
                }
                Spacer()
                Text(String(count)).font(.caption.monospacedDigit()).foregroundStyle(Stone.muted)
            }.font(.callout).padding(.horizontal,9).padding(.vertical,6).background(active ? accent.opacity(0.15):Color.clear,in:RoundedRectangle(cornerRadius:7)).padding(.leading,22).contentShape(Rectangle())
        }.buttonStyle(.plain).help(key.isEmpty ? label:key)
    }
    @State var pageSize=60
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
            Text("整理").font(.caption.bold()).foregroundStyle(Stone.muted).padding(.leading,10).padding(.top,20).padding(.bottom,4)
            nav("本地归档","archivebox")
            nav("Codex 归档","externaldrive")
            nav("废纸篓","trash")
            Spacer()
            Divider()

            HStack{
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
                    if !data.project.isEmpty {Image(systemName:"chevron.right").foregroundStyle(Stone.muted);Text((data.project as NSString).lastPathComponent).font(.title3.bold()).lineLimit(1).help(data.project)}
                    Spacer()
                    HStack {
                        Image(systemName:"magnifyingglass")
                        TextField("搜索项目、会话或 ID",text:$data.query).textFieldStyle(.plain).focused($focused).onSubmit{openFirst()}
                        if data.query.isEmpty{Text("⌘ K").font(.caption)}
                        else{Button{data.query=""}label:{Image(systemName:"xmark.circle.fill")}.buttonStyle(.plain)}
                    }.foregroundStyle(Stone.muted).padding(9).frame(width:255).frost(8)
                    if data.busy{ProgressView().controlSize(.small)}
                    else{Button{data.load()}label:{Image(systemName:"arrow.clockwise")}.buttonStyle(.plain).keyboardShortcut("r").help("重新扫描")}
                }
                if !data.error.isEmpty {Text(data.error).foregroundStyle(.red)}
                if !data.feedback.isEmpty {Label(data.feedback,systemImage:"checkmark.circle").foregroundStyle(Stone.success)}
                if logs {logList} else {sessions}
            }.padding(.horizontal,26).padding(.top,22).padding(.bottom,10).frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.topLeading)
        }.background(Stone.canvas).frame(minWidth:980,minHeight:690).disabled(data.busy)
        .onChange(of:data.section+data.project+data.query+data.period){_,_ in pageSize=60}
        .onChange(of:data.focus){_,_ in focused=true}

        .sheet(isPresented:$data.panel,onDismiss:{if data.dirty{data.dirty=false;data.load()}}){Inspector(data:data).preferredColorScheme(data.theme.scheme)}
    }
    var body:some View {
        let act=data.pending
        let caption:String=["trash":"移入本地废纸篓？","nativeRestore":"在 Codex 恢复副本？"][""+act] ?? "在 Codex 归档副本？"
        let info=act=="trash" ? "只在 EasySession 隐藏，可从废纸篓恢复。":"仅操作导入的副本。请先关闭该会话。此操作会改变 Codex 中的状态。"
        let lines=["title","cwd","id"].map{data.candidate.s($0)}+[info]
        let shown=Binding<Bool>(get:{!data.pending.isEmpty},set:{if !$0 {data.pending=""}})
        return layout.alert(caption,isPresented:shown){
            Button("取消",role:.cancel){}
            Button("确认",role:.destructive){data.organize(data.candidate,act,true)}
        }message:{Text(lines.joined(separator:"\n"))}.preferredColorScheme(data.theme.scheme)
    }
    var grouped:[Object] {data.rows.filter{data.group($0)}}
    var filtered:[Object] {
        let cutoff=data.period=="全部时间" ? 0:Int(Date().timeIntervalSince1970)-(data.period=="近 7 天" ? 7:30)*86400
        return grouped.filter{(data.project.isEmpty || data.project==$0.directory) && $0.number("mtime")>=cutoff && $0.matches(data.query)}.sorted{$0.number("mtime")>$1.number("mtime")}
    }
    func openFirst(){
        if logs {if let r=data.receipts.first(where:{$0.matches(data.query)}) {data.showReceipt(r)}}
        else if let r=filtered.first {data.select(r)}
    }
    var sessions:some View {
        let list=filtered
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
                HStack(spacing:12){Badge(src:data.section);Text(t.yes("available") ? "已检测到本机入口":"未检测到入口，仍可读取已有转录");Divider().frame(height:16);Text(t.s("cap"));Spacer();Text("\(projects.count) 个项目")}.foregroundStyle(Stone.muted).padding(.bottom,4)
            } else if ["本地归档","废纸篓","Codex 归档"].contains(data.section){
                Label(data.section=="Codex 归档" ? "读取 Codex 归档目录。仅本应用导入的副本可在此恢复。":"只改变 EasySession 中的显示状态。原工具的文件和历史保持不变。",systemImage:"info.circle").foregroundStyle(Stone.muted)
            }
            HStack{
                Text("会话").font(.headline)
                Text("\(list.count)").font(.callout.monospacedDigit()).foregroundStyle(Stone.muted)
                Spacer()
                Menu{
                    Button("所有项目"){data.project=""}
                    ForEach(projects,id:\.self){p in Button(p){data.project=p}}
                }label:{Label(data.project.isEmpty ? "所有项目":URL(fileURLWithPath:data.project).lastPathComponent,systemImage:"folder")}.menuStyle(.borderlessButton).padding(.horizontal,9).padding(.vertical,5).frost(8).frame(maxWidth:190)
                Picker("",selection:$data.period){ForEach(["全部时间","近 7 天","近 30 天"],id:\.self){Text($0)}}.labelsHidden().pickerStyle(.menu).buttonStyle(.borderless).frame(width:105)
            }.padding(.top,5)
            if list.isEmpty {empty}
            else {
                ScrollView{
                    LazyVStack(spacing:0){
                        ForEach(list.indices.prefix(pageSize),id:\.self){i in
                            Entry(data:data,r:list[i])
                            Divider().padding(.leading,60)
                        }
                    if list.count>pageSize {Button("再显示 60 条"){pageSize+=60}.buttonStyle(StoneButton()).padding(10)}
                    }.padding(6)
                }.frost(15).clipShape(RoundedRectangle(cornerRadius:15)).id(data.section+data.query+data.period+data.project)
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
                            VStack(alignment:.leading,spacing:2){Text(r.displayTitle).lineLimit(1);Text(r.folder).font(.caption).lineLimit(1).foregroundStyle(Stone.muted)}
                            Spacer(minLength:1)
                        }.contentShape(Rectangle())
                    }.buttonStyle(.plain).help("迁移预览")
                    Button{open();data.resume(r)}label:{Image(systemName:"arrow.up.forward.square")}.buttonStyle(.plain).help(r.s("src")=="AG App" ? "打开应用":"继续原会话")
                    Menu{
                        ForEach(data.destinations.filter{$0 != r.s("src")},id:\.self){dest in MigrationButton(destination:dest){open();data.select(r,dest)}}
                    }label:{Image(systemName:"arrow.triangle.branch")}.menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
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
        data.rows[4]["cwd"]="/Archive/Atlas"
        data.rows[7]["cwd"]=""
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
        let packet:Object=["events":events,"caps":["Codex Desktop":"原生轨迹与文字引用"]]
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
                self.data.receipt=["src":"AG App","target":"Claude","cwd":"/Demo/EasySession","command":"claude --resume demo","suggestedTitle":"【from Antigravity App】 测试任务","state":"已回读","path":"/Demo/History/example.jsonl"]
            }
            if i==5 {
                self.data.receipt=[:];self.data.step=2
                self.data.plan["plans"]=["Codex":["mode":"REVIEW","requiresReview":true,"evidence":"示例：恢复后核对偏移量。"]]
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
