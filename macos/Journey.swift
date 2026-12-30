import SwiftUI
import AppKit

struct Steps:View {
    let step:Int
    var desktop=false
    var body:some View {
        HStack(spacing:10){
            ForEach(1...4,id:\.self){i in
                if i>1{Rectangle().fill(Color.secondary.opacity(0.25)).frame(width:24,height:1)}
                ZStack{
                    Circle().fill(i<=step ? accent:Color.secondary.opacity(0.16))
                    if i<step {Image(systemName:"checkmark").foregroundStyle(.white)}
                    else{Text(String(i)).foregroundStyle(i==step ? Color.white:Color.secondary)}
                }.frame(width:23,height:23).font(.caption.bold())
                Text(["目标与项目","核对历史","导入",desktop ? "核对桌面":"完成"][i-1]).font(.callout.weight(i==step ? .bold:.regular)).foregroundStyle(i==step ? Color.primary:.secondary)
            }
        }
    }
}
struct Round:View {
    let t:Object
    let i:Int
    @State var expanded=false
    var body:some View {
        HStack(alignment:.top,spacing:14) {
            VStack(spacing:5){
                Text("\(i+1)").font(.system(size:12,weight:.bold,design:.rounded)).foregroundStyle(accent).frame(width:25,height:25).background(accent.opacity(0.12),in:Circle())
                Rectangle().fill(accent.opacity(0.17)).frame(width:1)
            }
            VStack(alignment:.leading,spacing:12){
                if !t.s("time").isEmpty {Text(String(t.s("time").prefix(19)).replacingOccurrences(of:"T",with:" ")).font(.caption).foregroundStyle(.secondary)}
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
                        Label(files.joined(separator:"   "),systemImage:"doc").foregroundStyle(.secondary).font(.caption).lineLimit(expanded ? nil:1)
                    }
                    if expanded{
                        Divider()
                        if let tools=t["tools"] as? [String],!tools.isEmpty {Text(tools.joined(separator:"  ")).font(.caption.monospaced()).foregroundStyle(accent)}
                        let output=t["output"] as? [String] ?? []
                        ForEach(output.indices,id:\.self){n in Readable(output[n]).textSelection(.enabled).lineSpacing(3)}
                        Text("可见回复节选   ·   \(t.number("results")) 条工具结果未展开").font(.caption).foregroundStyle(.secondary)
                    }
                }.padding(13).background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:12))
            }.padding(.bottom,20)
        }
    }
}
struct Preferences:View {
    @AppStorage("recapEngine") var engine="本机"
    @AppStorage("recapClaudeModel") var claudeModel=""
    @AppStorage("recapLauncher") var launcher=""
    @Environment(\.dismiss) var dismiss
    var body:some View {
        VStack(alignment:.leading,spacing:18){
            HStack{Text("Recap 设置").font(.title2.bold());Spacer();Button("完成"){dismiss()}.keyboardShortcut(.defaultAction)}
            Picker("",selection:$engine){ForEach(["本机","Codex","Claude"],id:\.self){Text($0)}}.labelsHidden().pickerStyle(.segmented)
            if engine=="本机" {Label("仅提取对话线索，不调用模型",systemImage:"lock")}
            else {
                HStack{Badge(src:engine);Text(engine=="Claude" ? "Claude Code":"Codex App Server").font(.headline)}
                if engine=="Codex" {
                    Text("沿用 Codex 当前配置和登录状态")
                } else {
                    TextField("模型，留空沿用本机",text:$claudeModel)
                    Text(launcher.isEmpty ? "~/.local/bin/claude":launcher).lineLimit(1).truncationMode(.middle)
                    HStack{
                        Button("选取可信启动器…"){
                            let p=NSOpenPanel();p.showsHiddenFiles=true
                            if p.runModal() == .OK,let u=p.url {launcher=u.path}
                        }
                        Button("恢复默认"){launcher=""}
                    }
                    Text("仅选可信且原样转发参数的启动器。禁止跳过权限检查。").foregroundStyle(.secondary)
                }
                Text("每次发送前核对文本。使用 CLI 既有认证和模型额度，不要在这里输入密钥。").font(.callout)
            }
            Divider()
            Label("agy 暂未提供可核验的全工具禁用模式",systemImage:"info.circle").font(.caption).foregroundStyle(.secondary)
        }.padding(24).frame(width:454).textFieldStyle(.roundedBorder)
    }
}
struct Journey:View {
    @ObservedObject var data:Store
    @State var tab="对话"
    @State var prefs=false
    @State var consent=false
    @State var eventSheet=false
    var packet:Object{p["packet"] as? Object ?? [:]}
    var records:[Object]{packet["events"] as? [Object] ?? []}
    var eventsButton:some View {
        Button{eventSheet=true}label:{Label("历史事件 \(data.eventIDs.count)/\(records.count)",systemImage:"list.bullet.rectangle")}.help("选择带入目标的历史事件")
    }
    @AppStorage("recapEngine") var engine="本机"
    @AppStorage("recapClaudeModel") var claudeModel=""
    @AppStorage("recapLauncher") var launcher=""
    var r:Object{data.row}
    var p:Object{data.plan}
    var dest:String{data.target}
    var desk:Bool{dest=="Codex" && data.desktop}
    var timeline:[Object] {p["timeline"] as? [Object] ?? []}
    var items:[[String]] {p["items"] as? [[String]] ?? []}
    var kept:[Int] {items.indices.filter{!data.excluded.contains($0)}}
    var body:some View {
        VStack(alignment:.leading,spacing:16){
            switch data.step {
            case 0:overview
            case 1:destination
            case 2:review
            default:running
            }
        }.frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.topLeading)
        .onChange(of:data.demoTab){_,v in if v=="Events"{eventSheet=true}else if v=="CloseEvents"{eventSheet=false}else{tab=v}}
        .sheet(isPresented:$eventSheet){EventPanel(data:data,target:desk ? "Codex Desktop":dest)}
        .onChange(of:data.excluded){_,values in
            data.eventIDs.subtract(records.filter{values.contains($0.number("index"))}.map{$0.number("seq")})
        }
        .onChange(of:dest){_,_ in data.eventIDs=[]}
        .onChange(of:data.desktop){_,_ in data.eventIDs=[]}
        .sheet(isPresented:$prefs){Preferences()}
        .sheet(isPresented:$consent){sendSheet}
    }
    var overview:some View {
        VStack(alignment:.leading,spacing:14){
            HStack(spacing:12){
                Badge(src:r.s("src"),size:42)
                VStack(alignment:.leading,spacing:4){
                    Text(r.displayTitle).font(.title3.bold()).lineLimit(1)
                    Text(r.folder+"    "+String(timeline.count)+" 轮用户输入").foregroundStyle(.secondary)
                }
                Spacer()
                Picker("",selection:$tab){Text("对话").tag("对话");Text("Recap").tag("Recap")}.labelsHidden().pickerStyle(.segmented).frame(width:148)
            }
            Divider()
            if tab=="对话" {
                if timeline.isEmpty{ContentUnavailableView("没有可识别的用户输入",systemImage:"text.bubble")}
                else {
                    ScrollViewReader{scroll in
                        ScrollView{LazyVStack(alignment:.leading,spacing:0){
                            ForEach(timeline.indices,id:\.self){i in Round(t:timeline[i],i:i).id(i)}
                        }.padding(.trailing,6)}
                        HStack{
                            Button("首轮"){scroll.scrollTo(0,anchor:.top)}
                            Button("末轮"){scroll.scrollTo(timeline.count-1,anchor:.top)}
                            Spacer()
                            Text("总耗时按首末事件计算").font(.caption).foregroundStyle(.secondary)
                        }
                    }
                }
            } else {summary}
            Divider()
            HStack{
                if !records.isEmpty{eventsButton}
                Button{prefs=true}label:{Label("Recap 设置",systemImage:"gearshape")}.buttonStyle(.plain)
                Spacer()
                Button{data.step=1}label:{Label("迁移到…",systemImage:"arrow.right")}.buttonStyle(.borderedProminent).controlSize(.large)
            }
        }
    }
    var summary:some View {
        VStack(alignment:.leading,spacing:12){
            HStack{
                if data.cache["fields"] != nil {
                    Picker("",selection:$data.ai){
                        Text("本地提取").tag(false);Text(data.cache.s("engine")+(data.cache.yes("stale") ? " · 已过期":"")).tag(true)
                    }.labelsHidden().pickerStyle(.segmented).frame(width:226)
                } else{Label("本地提取",systemImage:"lock")}
                Spacer()
                if engine=="本机"{Button("选择模型入口"){prefs=true}}
                else{Button(data.busy ? "生成中…":"使用 "+engine+" 生成…"){consent=true}.disabled(p.s("payload").isEmpty)}
            }
            ScrollView{
                VStack(alignment:.leading,spacing:16){
                    ForEach(["标题","目标","进展","决策","改动","待办","下一步"],id:\.self){key in
                        HStack(alignment:.firstTextBaseline,spacing:14){
                            Text(key).foregroundStyle(.secondary).frame(width:52,alignment:.leading)
                            Text(data.summary.s(key)).font(key=="标题" ? .headline:.body).lineSpacing(4).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)
                        }
                    }
                }.padding(18).background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:14))
            }
        }
    }
    var sendSheet:some View {
        VStack(alignment:.leading,spacing:15){
            Text("发送给 "+engine+" 的模型服务？").font(.title2.bold())
            Text("仅发送下方节选，可能计费。请核对隐私和服务商。")
            ScrollView{Text(p.s("payload")).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading).padding()}.background(.quaternary,in:RoundedRectangle(cornerRadius:10))
            HStack{
                Button("取消"){consent=false}.keyboardShortcut(.cancelAction)
                Spacer()
                Button("仅发送这一次"){
                    consent=false
                    data.ask(["engine":engine,"model":engine=="Codex" ? "":claudeModel,"launcher":launcher])
                }.buttonStyle(.borderedProminent)
            }
        }.padding(24).frame(width:582,height:465)
    }
    var route:some View {
        HStack(spacing:12){
            Badge(src:r.s("src"),size:40)
            Text(r.s("src")).font(.headline)
            Image(systemName:"arrow.right").foregroundStyle(.secondary)
            Badge(src:dest,size:40)
            Text(desk ? "Codex Desktop":dest=="agy" ? "Antigravity CLI":dest+" CLI").font(.headline)
            Spacer()
            Text(r.folder).lineLimit(1).foregroundStyle(.secondary)
        }
    }
    var destination:some View {
        VStack(alignment:.leading,spacing:18){
            route
            Divider()
            Text("目标入口").font(.headline)
            LazyVGrid(columns:[GridItem(.flexible()),GridItem(.flexible())],spacing:10){
                ForEach(data.tools.indices,id:\.self){ index in
                    let tool=data.tools[index]
                    let id=tool.s("src")
                    if id != r.s("src") {
                        if id == "Codex" {
                            tile(id,"Codex Desktop","登记项目并导入历史",true,!p.yes("desktop"))
                            tile(id,"Codex CLI","仅模型上下文",false,false)
                        } else {
                            tile(id,tool.s("name"),tool.s("cap"),false,!tool.yes("target"))
                        }
                    }
                }
            }
            Text("工作目录").font(.headline)
            HStack{
                Image(systemName:"folder")
                Text(r.s("cwd").isEmpty ? "请选择已有目录":r.s("cwd")).lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                Spacer()
                Button("选择…"){
                    let picker=NSOpenPanel();picker.canChooseDirectories=true;picker.canChooseFiles=false
                    if picker.runModal() == .OK,let u=picker.url {
                        data.eventIDs=[]
                        data.row["cwd"]=u.path
                        data.request(["op":"preview","row":data.row]){data.plan=$0 as? Object ?? [:];data.excluded=[]}
                    }
                }
            }.padding(12).background(.quaternary,in:RoundedRectangle(cornerRadius:10))
            if desk {
                Label("在 Codex 中打开目录，由你确认文件夹信任。沿用当前模型。",systemImage:"folder.badge.checkmark").font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            HStack{
                Button("查看对话"){data.step=0}
                Spacer()
                Button("核对历史"){data.step=2}.buttonStyle(.borderedProminent).controlSize(.large).disabled(r.s("cwd").isEmpty)
            }
        }
    }
    func tile(_ src:String,_ name:String,_ hint:String,_ desktop:Bool,_ off:Bool)->some View {
        let selected=src==dest && desktop==desk && !off
        return Button{data.target=src;data.desktop=desktop}label:{
            HStack(spacing:12){
                Badge(src:src)
                VStack(alignment:.leading,spacing:4){Text(name).font(.headline);Text(hint).font(.caption).foregroundStyle(.secondary)}
                Spacer()
                Image(systemName:selected ? "checkmark.circle.fill":off ? "lock":"circle").foregroundStyle(selected ? accent:Color.secondary)
            }.padding(14).background(selected ? accent.opacity(0.09):Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:13)).overlay(RoundedRectangle(cornerRadius:13).stroke(selected ? accent:Color.primary.opacity(0.09)))
        }.buttonStyle(.plain).disabled(off)
    }
    var review:some View {
        VStack(alignment:.leading,spacing:14){
            route
            HStack{
                Text("保留 \(kept.count) / \(items.count) 条").font(.headline)
                Spacer()
                let filters=(p["warnings"] as? Object)?["warnings"] as? Object
                Label("脱敏 "+String(filters?.number("脱敏") ?? 0)+" 项",systemImage:"lock.shield").foregroundStyle(.secondary)
                if !records.isEmpty{eventsButton}
                Button("全部选中"){data.excluded=[]}
                Button("全部排除"){data.excluded=Set(items.indices)}
            }
            ReviewTimeline(data:data,items:items)
            if let counts=p["counts"] as? Object,counts.number("省略")+counts.number("长消息截断")+counts.number("末段截断")>0 {
                Label("已省略 \(counts.number("省略")) 条，截断 \(counts.number("长消息截断")+counts.number("末段截断")) 条",systemImage:"scissors").font(.caption).foregroundStyle(.orange)
            }
            DisclosureGroup("兼容性与脱敏"){
                Text("保留最近 24,000 字，优先保留最新用户输入。其他消息每条最多 4,000 字。原始工具输出、附件内容、隐藏推理不转移。请排除敏感信息。").font(.caption)
            }
            HStack{
                Button("返回"){data.step=1}
                Spacer()
                if let first=kept.first,items[first][0] != "user"{Text("请从用户消息开始").foregroundStyle(.orange)}
                Button(dest=="agy" ? "确认生成交接文本":desk ? "导入并打开 Codex":"确认导入"){data.send(dest)}.buttonStyle(.borderedProminent).controlSize(.large).disabled(kept.first.map{items[$0][0] != "user"} ?? true)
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
                    else{Image(systemName:!data.error.isEmpty && i==data.stages.count-1 ? "exclamationmark.circle":"checkmark.circle.fill").foregroundStyle(accent)}
                    Text(data.stages[i]).font(.headline)
                }
            }
            if data.busy && data.stages.last?.contains("文件夹信任")==true {Text("请切换到 Codex。仅在信任目标目录时确认，拒绝后请在这里取消。").foregroundStyle(.secondary)}
            if !data.busy {
                Text("先在迁移记录中核对已有副本。相同任务会沿用收据。")
                Button("返回检查"){data.step=2;data.error=""}
            }
            Spacer()
        }.padding(8)
    }
}
