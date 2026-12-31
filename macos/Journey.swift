import SwiftUI
import AppKit

struct Steps:View {
    let step:Int
    var desktop=false
    var withSummary=false
    var showingSummary=false
    var current:Int {step + ((showingSummary || (withSummary && step>=3)) ? 1:0)}
    var titles:[String]{["目标与项目","核对历史"]+(withSummary ? ["摘要"]:[])+["导入",desktop ? "核对桌面":"完成"]}
    var body:some View {
        HStack(spacing:10){
            ForEach(1...titles.count,id:\.self){i in
                if i>1{Rectangle().fill(Color.secondary.opacity(0.25)).frame(width:24,height:1)}
                ZStack{
                    RoundedRectangle(cornerRadius:7,style:.continuous).fill(i==current ? Stone.action : i<current ? Stone.success.opacity(0.13):Color.secondary.opacity(0.1))
                    if i<current {Image(systemName:"checkmark").foregroundStyle(Stone.success)}
                    else{Text(String(i)).foregroundStyle(i==current ? Stone.onAction:Stone.muted)}
                }.frame(width:23,height:23).font(.caption.bold())
                Text(titles[i-1]).font(.callout.weight(i==current ? .bold:.regular)).foregroundStyle(i==current ? Color.primary:.secondary)
            }
        }
    }
}
struct Round:View {
    let summary:Object
    let i:Int
    let query:Object
    @State private var detail:Object?
    var t:Object { expanded && detail?["error"] == nil ? detail ?? summary : summary }
    init(t:Object,i:Int,query:Object = [:]) {
        self.summary=t
        self.i=i
        self.query=query
    }
    @State var expanded=false
    var body:some View {
        HStack(alignment:.top,spacing:14) {
            VStack(spacing:5){
                Text("\(i+1)").font(.system(size:12,weight:.bold,design:.rounded)).foregroundStyle(accent).frame(width:25,height:25).background(accent.opacity(0.12),in:Circle())
                Rectangle().fill(accent.opacity(0.17)).frame(width:1)
            }
            VStack(alignment:.leading,spacing:12){
                if !t.s("time").isEmpty {Text(String(t.s("time").prefix(19)).replacingOccurrences(of:"T",with:" ")).font(.caption).foregroundStyle(Stone.muted)}
                Readable(t.s("input")).font(.system(size:15)).lineSpacing(4).textSelection(.enabled).fixedSize(horizontal:false,vertical:true)
                VStack(alignment:.leading,spacing:10){
                    Button{expanded.toggle()}label:{
                        HStack(spacing:18){
                            Label("\(t.number("messages")) 条回复",systemImage:"text.bubble")
                            Label("\(t.number("calls")) 次调用",systemImage:"wrench.and.screwdriver")
                            if let seconds=t["elapsed"] as? Double {
                                Label("总耗时 "+String(format:"%.1f 秒",seconds),systemImage:"clock")
                            }
                            Spacer()
                            Image(systemName:expanded ? "chevron.up":"chevron.down")
                        }.font(.callout.weight(.medium)).contentShape(Rectangle())
                    }.buttonStyle(.plain)
                    if let files=t["files"] as? [String],!files.isEmpty {
                        Label(files.joined(separator:"   "),systemImage:"doc").foregroundStyle(Stone.muted).font(.caption).lineLimit(expanded ? nil:1)
                    }
                    if expanded{
                        Divider()
                        if !query.isEmpty && detail == nil { ProgressView().controlSize(.small) }
                        if let error=detail?["error"] as? String { Text(error).foregroundStyle(Stone.muted) }
                        if let tools=t["tools"] as? [String],!tools.isEmpty {Text(tools.joined(separator:"  ")).font(.caption.monospaced()).foregroundStyle(accent)}
                        if query.isEmpty || (detail != nil && detail?["error"] == nil) {
                            let output=t["output"] as? [String] ?? []
                            ForEach(output.indices,id:\.self){n in Readable(output[n]).textSelection(.enabled).lineSpacing(3)}
                            Text("可见回复节选   ·   \(t.number("results")) 条工具结果未展开").font(.caption).foregroundStyle(Stone.muted)
                        }
                    }
                }.padding(13).frost(12)
            }.padding(.bottom,20)
        }.task(id:expanded) {
            guard expanded, !query.isEmpty else { detail = nil; return }
            let result = await HistoryLoader.detail(query)
            if !Task.isCancelled { detail = result }
        }
    }
}
struct Journey:View {
    @ObservedObject var data:Store
    @State var seededFor=""
    @State var eventSheet=false
    var packet:Object{p["packet"] as? Object ?? [:]}
    var records:[Object]{packet["events"] as? [Object] ?? []}
    var eventTarget:String{desk ? "Codex Desktop":dest}
    var choices:EventChoices {EventChoices(events:records,target:eventTarget,excluded:data.excluded)}
    @ViewBuilder var eventsButton:some View {
        let count=records.count+packet.number("omitted")
        if records.isEmpty {
            Text("历史事件 · "+choices.reason).font(.caption).foregroundStyle(Stone.muted)
        } else {
            Button{eventSheet=true}label:{
                Label("历史事件  识别 \(count) · 可迁入 \(choices.allowed.count) · 已选 \(data.eventIDs.count)",systemImage:"list.bullet.rectangle")
            }.help("查看已识别的记录及安全结果，按需取消")
        }
    }
    var r:Object{data.row}
    var p:Object{data.plan}
    var dest:String{data.target}
    var desk:Bool{dest=="Codex" && data.desktop}
    var timeline:[Object] {p["timeline"] as? [Object] ?? []}
    var items:[[String]] {p["items"] as? [[String]] ?? []}
    var window:Object{data.windowPlan}
    var handoff:Bool{dest=="agy" || appTarget}
    var need:Bool{handoff && window.yes("requiresReview")}
    var recalculationKey:String {"\(data.step)-\(dest)-\(data.excluded.sorted())-\(p.s("sourceHash"))"}
    var appTarget:Bool {dest=="AG App"}
    var targetName:String {appTarget ? "Antigravity App" : desk ? "Codex Desktop":dest=="Codex" ? "Codex CLI":dest=="Claude" ? "Claude Code":"Antigravity CLI"}
    var kept:[Int] {items.indices.filter{!data.excluded.contains($0)}}
    var body:some View {
        VStack(alignment:.leading,spacing:16){
            switch data.step {
            case 0:overview
            case 1:destination
            case 2:if data.showingSummary {SummaryStep(data:data)}else{review}
            default:running
            }
        }.frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.topLeading)
        .onChange(of:data.demoTab){_,v in if v=="Events"{eventSheet=true}else if v=="CloseEvents"{eventSheet=false}}
        .sheet(isPresented:$eventSheet){EventPanel(data:data,target:desk ? "Codex Desktop":dest)}
        .task(id:recalculationKey){
            guard data.step==2,!data.excluded.isEmpty,!kept.isEmpty,window.isEmpty,!data.shots else{return}
            do { try await Task.sleep(for:.milliseconds(320)) } catch { return }
            guard !Task.isCancelled, data.panel, !data.busy else{return}
            data.checkpoint()
        }
        .onChange(of:data.excluded){_,_ in
            data.resetSummary();data.revised=[:]
            data.eventIDs.formIntersection(Set(choices.allowed.map{$0.number("seq")}))
        }
        .onChange(of:dest){_,_ in data.resetSummary();data.revised=[:]}
        .onChange(of:data.step){_,step in
            if step==2 && seededFor != eventTarget {
                seededFor=eventTarget
                data.eventIDs=choices.defaults
            }
        }
    }
    func historyQuery(_ turn:Object)->Object {
        guard !p.s("historyVersion").isEmpty else { return [:] }
        return ["op":"history","row":["src":r.s("src"),"path":r.s("path"),"id":r.s("id")],
                "historyVersion":p.s("historyVersion"),"start":turn.number("line"),"end":turn.number("end")]
    }
    var overview:some View {
        let timeline=self.timeline
        return VStack(alignment:.leading,spacing:14){
            HStack(spacing:12){
                Badge(src:r.s("src"),size:42)
                VStack(alignment:.leading,spacing:4){
                    Text(r.displayTitle).font(.title3.bold()).lineLimit(1)
                    Text(r.folder+"    "+(timeline.isEmpty ? "无用户输入 · 只读":String(timeline.count)+" 轮用户输入")).foregroundStyle(Stone.muted)
                }
                Spacer()
            }
            Divider()
                if r.number("agentDepth")>0 {
                    HStack(spacing:12){
                        Label("子代理 · "+r.s("agentName"),systemImage:"arrow.turn.down.right")
                        if !r.s("agentStatus").isEmpty {Text(r.s("agentStatus")).foregroundStyle(Stone.muted)}
                        Spacer()
                        Text("父会话 "+r.s("parentID")).lineLimit(1).truncationMode(.middle).textSelection(.enabled).help(r.s("parentID"))
                    }.font(.callout)
                }
                if timeline.isEmpty{ActivityPreview(record:p["unanchored"] as? Object ?? [:])}
                else {
                    ScrollViewReader{scroll in
                        ScrollView{LazyVStack(alignment:.leading,spacing:0){
                            ForEach(timeline.indices,id:\.self){i in
                                Round(t:timeline[i],i:i,query:historyQuery(timeline[i])).id(i)
                            }
                        }.padding(.trailing,6)}.defaultScrollAnchor(.bottom)
                        HStack{
                            Button("最旧",systemImage:"arrow.up"){scroll.scrollTo(0,anchor:.top)}
                            Button("最新",systemImage:"arrow.down"){scroll.scrollTo(timeline.count-1,anchor:.bottom)}
                            Spacer()
                            Text("总耗时按首末事件计算").font(.caption).foregroundStyle(Stone.muted)
                        }
                    }
                }
            Divider()
            HStack{
                Spacer()
                if timeline.isEmpty {FinderLocation(path:r.s("path"),directory:false)} else {Button{data.preparePlan { data.step=1 }}label:{Label("迁移到…",systemImage:"arrow.right")}.buttonStyle(StoneButton(primary:true)).controlSize(.large)}
            }
        }
    }
    var route:some View {
        HStack(spacing:10){
            Badge(src:r.s("src"),size:28)
            Text(r.displayTitle).font(.headline).lineLimit(1)
            Image(systemName:"arrow.right").foregroundStyle(Stone.muted)
            Badge(src:dest,size:28)
            Text(targetName).font(.headline).fixedSize()
            Spacer()
            Text(r.folder).foregroundStyle(Stone.muted).lineLimit(1)
        }
    }
    var sourceLabel:String {data.tools.first{$0.s("src")==r.s("src")}?.s("name") ?? r.s("src")}
    var directoryHint:String {
        switch dest{
        case "Claude":return "预计会话目录"
        case "agy","AG App":return "本机交接目录"
        default:return "默认会话目录"
        }
    }
    func pathLine(_ label:String,_ path:String)->some View{
        HStack(alignment:.firstTextBaseline){
            Text(label).foregroundStyle(Stone.muted).frame(width:100,alignment:.leading)
            Text(path.isEmpty ? "尚未确定":path).textSelection(.enabled).lineLimit(2).truncationMode(.middle).help(path)
            Spacer()
        }.font(.callout)
    }
    @ViewBuilder var destination:some View {
        ScrollView{VStack(alignment:.leading,spacing:14){
            HStack(spacing:12){
                Badge(src:r.s("src"),size:36)
                VStack(alignment:.leading,spacing:4){
                    Text(r.displayTitle).font(.title3.bold()).lineLimit(1)
                    Text("来自 "+sourceLabel).lineLimit(1).truncationMode(.middle).foregroundStyle(Stone.muted).help(data.sourceFolder)
                }
            }
            Text("迁移到").font(.headline)
            LazyVGrid(columns:[GridItem(.flexible()),GridItem(.flexible())],spacing:10){
                ForEach(data.tools.indices,id:\.self){ index in
                    let tool=data.tools[index]
                    let id=tool.s("src")
                    if id != r.s("src") {
                        if id == "Codex" {
                            tile(id,"Codex Desktop","登记项目并导入历史",true,!p.yes("desktop"))
                            tile(id,"Codex CLI","原生会话",false,false)
                        } else {
                            tile(id,tool.s("name"),id=="AG App" ? "新会话转交" : id=="agy" ? "在新会话中继续":id=="Claude" ? "原生会话 · 终端恢复":"仅可作为来源",false,!tool.yes("target"))
                        }
                    }
                }
            }
            VStack(alignment:.leading,spacing:9){
                pathLine("源项目",data.sourceFolder)
                pathLine("来源文件",r.s("path"))
                if !p.s("sourceIndex").isEmpty {pathLine("可用本地索引",p.s("sourceIndex"))}
                Divider()
                pathLine("目标项目",p.yes("projectAvailable") ? r.s("cwd"):"")
                pathLine(directoryHint,(p["destinationRoots"] as? Object)?.s(dest) ?? "")
            }.padding(12).frost(8)
            if !p.yes("projectAvailable"){
                Label(r.s("cwd").isEmpty ? "无法确定唯一本地项目。请在源工具中核对关联，再重新预览。":"源项目目录不可用。请恢复原目录，再重新预览。",systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
            }else{
                Text(appTarget ? "仅准备本地交接文件。打开 App 后按 ⇧⌘K 选择目标项目，在新会话粘贴并发送。":dest=="agy" ? "沿用源项目。提交交接内容后，Antigravity CLI 才会建立新会话。":"沿用源项目，不复制代码。实际文件位置见迁移记录。"+(desk ? "首次打开可能需要确认信任。":"")).font(.callout).foregroundStyle(Stone.muted)
            }
        }.frame(maxWidth:.infinity,alignment:.leading).padding(.horizontal,2)}
            HStack{
                Button("查看对话"){if p["historyVersion"] == nil && !data.shots {data.loadHistory()} else {data.step=0}}
                Spacer()
                Button("下一步"){data.step=2}.buttonStyle(StoneButton(primary:true)).controlSize(.large).disabled(!p.yes("projectAvailable"))
            }
    }
    func tile(_ src:String,_ name:String,_ hint:String,_ desktop:Bool,_ off:Bool)->some View {
        let selected=src==dest && desktop==desk && !off
        return Button{data.target=src;data.desktop=desktop}label:{
            HStack(spacing:12){
                Badge(src:src)
                VStack(alignment:.leading,spacing:4){Text(name).font(.headline);Text(hint).font(.caption).foregroundStyle(Stone.muted)}
                Spacer()
                Image(systemName:selected ? "checkmark.circle.fill":off ? "lock":"circle").foregroundStyle(selected ? accent:Color.secondary)
            }.padding(14).frost(12,selected:selected)
        }.buttonStyle(.plain).disabled(off)
    }
    @ViewBuilder var windowBar:some View {
        if !kept.isEmpty && window.isEmpty && !data.shots{
            HStack {
                if data.error.isEmpty{Label("正在核对所选消息…",systemImage:"clock").foregroundStyle(Stone.muted)}
                else {Button("重试"){data.checkpoint()}}
            }
        }else if !kept.isEmpty{
            if !handoff {
                Label(window.s("mode")=="REUSE" && (dest != "Codex" || p.yes("desktop")) ? "原生会话 · 保留历史与压缩边界":"原生会话 · 不调用模型",systemImage:"text.bubble").font(.callout).foregroundStyle(Stone.muted)
            } else if need { Label("对话较长，下一步需补充摘要",systemImage:"text.alignleft").foregroundStyle(Stone.muted) }
            else {
                HStack{
                    Label(window.s("mode")=="REUSE" ? "沿用已有摘要 · 不依赖大模型":"不依赖大模型",systemImage:"lock").foregroundStyle(Stone.muted)
                    Spacer()
                    Toggle("下一步补充摘要",isOn:$data.wantsSummary).toggleStyle(.checkbox)
                        .onChange(of:data.wantsSummary){_,on in if !on {data.resetSummary()}}
                }.font(.callout)
            }
        }
    }
    var review:some View {
        VStack(alignment:.leading,spacing:12){
            route
            HStack{
                MessageSelection(total:items.count,excluded:$data.excluded)
                Spacer()
                eventsButton
            }
            if !records.isEmpty && !choices.reason.isEmpty {Text(choices.reason).foregroundStyle(Stone.muted).font(.caption)}
            windowBar
            ReviewTimeline(data:data,items:items)
            DisclosureGroup("隐私与迁移范围"){
                VStack(alignment:.leading,spacing:6){
                    Text("已尝试遮盖密钥等敏感内容，请再检查私密信息。保留的对话、工具参数和结果仍以明文保存在本机。")
                    Text("只向目标带入选中的工具记录，不重新执行命令。超长内容可按索引查看。排除消息后不沿用原摘要。")
                    DisclosureGroup("技术详情"){
                        let filters=(p["warnings"] as? Object)?["warnings"] as? Object
                        Text("过滤 \(filters?.number("脱敏") ?? 0) 项 · 工具配对 \(window.number("pairs")) · 未配对 \(window.number("unpaired")) · 缺行 \(window.number("gaps"))")
                        if handoff { Text("\(window.s("state")) · \(window.number("lines")) 行 · 估算 \(window.number("projectedBytes")) / \(window.number("limit")) 字节") }
                        else { Text("仅转换可核实的已完成操作。技能与未配对事件留在本地索引，签名与加密状态保留在源文件。")
                            if dest=="Codex" && !p.yes("desktop"){Text("独立 CLI 仅导入正文与工具配对，原始时间与压缩边界保留在本机。")} }
                    }
                }.font(.callout).foregroundStyle(Stone.muted).frame(maxWidth:.infinity,alignment:.leading).padding(.top,4)
            }
            HStack{
                Button("返回"){data.step=1}
                Spacer()
                if let first=kept.first,items[first][0] != "user"{Text("请从用户消息开始").foregroundStyle(.orange)}
                else if !need && !data.wantsSummary {Text(appTarget ? "只准备本机转交内容，发送前可核对。":dest=="agy" ? "下一步只准备本机交接文件":"下一步将在目标项目创建会话").font(.caption).foregroundStyle(Stone.muted)}
                Button("下一步"){
                    if handoff && (need || data.wantsSummary) {data.enterSummary()}else{data.send(dest)}
                }.buttonStyle(StoneButton(primary:true)).controlSize(.large)
                    .disabled(window.isEmpty || (kept.first.map{items[$0][0] != "user"} ?? true))
            }
        }
    }
    var running:some View {
        VStack(alignment:.leading,spacing:20){
            route
            Divider()
            ForEach(data.stages.indices,id:\.self){i in
                HStack(spacing:12){
                    if i==data.stages.count-1 && data.busy{ProgressView().controlSize(.small)}
                    else{Image(systemName:!data.error.isEmpty && i==data.stages.count-1 ? "exclamationmark.circle":"checkmark.circle.fill").foregroundStyle(!data.error.isEmpty && i==data.stages.count-1 ? Color.red:Stone.success)}
                    Text(data.stages[i]).font(.headline)
                }
            }
            if data.busy && data.stages.last?.contains("文件夹信任")==true {Text("请切换到 Codex。仅在信任目标目录时确认，拒绝后请在这里取消。").foregroundStyle(Stone.muted)}
            if !data.busy {
                Text("先在迁移记录中核对已有副本。相同任务会沿用收据。")
                Button("返回检查"){data.step=2;data.error=""}
            }
            Spacer()
        }.padding(8)
    }
}

struct ActivityPreview:View {
    let record:Object
    var body:some View{
        let entries=record["entries"] as? [Object] ?? []
        VStack(alignment:.leading,spacing:12){
            HStack(spacing:16){
                Label("历史事件",systemImage:"clock").font(.headline)
                ForEach(["replies","calls","results","other"],id:\.self){key in
                    if record.number(key)>0 {
                        Text((["replies":"模型响应","calls":"工具调用","results":"工具结果","other":"其他事件"][key] ?? "")+" "+String(record.number(key))).foregroundStyle(Stone.muted)
                    }
                }
            }
            if entries.isEmpty {
                ContentUnavailableView("没有可展示的聊天正文",systemImage:"text.bubble")
            } else {
                ScrollView {
                    LazyVStack(alignment:.leading,spacing:10) {
                        ForEach(entries.indices,id:\.self){i in
                            let entry=entries[i]
                            HStack(alignment:.top,spacing:12) {
                                Text(entry.s("role")).font(.caption.bold()).foregroundStyle(Stone.muted)
                                Text(verbatim:entry.s("text")).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)
                            }.padding(10).frost(9)
                        }
                        if entries.count==100 {Text("仅预览前 100 项").font(.caption)}
                    }
                }
            }
        }
    }
}
