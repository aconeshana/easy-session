import SwiftUI

struct SummaryStep: View {
    @ObservedObject var data: Store
    private struct Choice:Identifiable {let id:String}
    @State private var consent:Choice?

    static func engines(_ target:String) -> [String] {
        let first = target == "AG App" ? "agy" : target
        return [first] + ["Codex","Claude","agy"].filter{$0 != first}
    }
    var engines:[String] { Self.engines(data.target) }
    var evidence:String { data.options.s("evidence") }
    var empty:Bool { data.draft.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty }
    func name(_ id:String)->String {
        switch id {
        case "agy": return "Antigravity CLI"
        case "Claude": return "Claude Code"
        default: return "Codex"
        }
    }
    func problem(_ id:String)->String {
        if id.isEmpty {return ""}
        if data.options.isEmpty {return data.busy ? "检查中":"入口未核实"}
        if evidence.isEmpty {return "没有可发送的摘录"}
        if (data.options["engines"] as? Object)?.yes(id) != true {return "本机入口不可用"}
        return ""
    }
    func option(_ id:String)->some View {
        let local = id.isEmpty
        let selected = data.draftEngine == id
        let issue = problem(id)
        return Button {
            if local {
                data.draftEngine=""
                data.draft=data.manualSummary
            } else {
                consent=Choice(id:id)
            }
        } label: {
            HStack(spacing:12){
                if local {Image(systemName:"lock.shield").font(.title2).frame(width:26,height:26)}
                else {Badge(src:id,size:26)}
                Text(local ? "不依赖大模型":name(id)).font(.headline)
                if id==engines.first && issue.isEmpty {Text("目标推荐").font(.caption.bold()).foregroundStyle(accent)}
                Spacer()
                Text(local ? (data.summaryRequired ? "手动填写":"直接迁移或手写") : issue.isEmpty ? "使用该工具的当前账号与额度":issue)
                    .font(.callout).foregroundStyle(Stone.muted)
                Image(systemName:selected ? "checkmark.circle.fill":local ? "circle":"chevron.right")
                    .foregroundStyle(selected ? accent:Color.secondary)
            }.padding(.horizontal,14).padding(.vertical,10)
                .frost(11,selected:selected)
                .contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(!issue.isEmpty)
    }
    var body:some View {
        VStack(alignment:.leading,spacing:10) {
            Text(data.summaryRequired ? "为较长的对话补充摘要":"补充摘要").font(.title2.bold())
            option("")
            ForEach(engines,id:\.self){id in option(id)}
            HStack {
                Text(data.draftEngine.isEmpty ? "手写摘要":name(data.draftEngine)+" · 核对摘要").font(.headline)
                if !data.summaryRequired {Text("可留空").foregroundStyle(Stone.muted)}
                Spacer()
                Text("\(data.draft.utf8.count) / 4096 B").font(.caption.monospacedDigit()).foregroundStyle(data.draft.utf8.count>4096 ? Color.orange:Color.secondary)
            }.padding(.top,4)
            TextEditor(text:$data.draft).font(.body).padding(8)
                .background(Color(nsColor:.textBackgroundColor),in:RoundedRectangle(cornerRadius:10))
                .onChange(of:data.draft){_,value in if data.draftEngine.isEmpty {data.manualSummary=value}}
            HStack{
                Button("返回"){data.showingSummary=false;data.error=""}
                Spacer()
                Text(data.summaryRequired && empty ? "请填写或生成摘要" : ["agy","AG App"].contains(data.target) ? "下一步准备本机交接文件":"下一步创建目标会话").font(.caption).foregroundStyle(Stone.muted)
                Button("下一步"){data.send(data.target)}.buttonStyle(StoneButton(primary:true)).controlSize(.large)
                    .disabled((data.summaryRequired && empty) || data.draft.utf8.count>4096 || data.shots)
            }
        }
        .onChange(of:data.demoTab){_,value in
            guard data.shots else{return}
            if value=="ConfirmSummary"{consent=Choice(id:engines[0])}
            if value=="CloseSummary"{consent=nil}
        }
        .sheet(item:$consent){ selected in
            let candidate=selected.id
            VStack(alignment:.leading,spacing:16){
                HStack{Badge(src:candidate,size:28);Text("发送给 "+name(candidate)+"？").font(.title2.bold())}
                Text("仅发送下方摘录，使用 "+name(candidate)+" 当前登录与额度。服务可能保留记录或计费。生成成功后替换当前摘要。")
                if candidate == data.row.s("src") || (candidate=="agy" && data.row.s("src")=="AG App"){
                    Label("这是来源工具所属的服务，请确认账号仍可用。",systemImage:"info.circle").foregroundStyle(Stone.muted)
                }
                ScrollView{Text(verbatim:evidence).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)}.padding(12).frost(8)
                HStack{
                    Button("取消"){consent=nil}.keyboardShortcut(.cancelAction)
                    Spacer()
                    Button("确认发送本次摘录"){consent=nil;data.checkpoint(engine:candidate)}
                        .buttonStyle(StoneButton(primary:true)).disabled(data.shots || !problem(candidate).isEmpty)
                }
            }.padding(22).frame(width:580,height:450).background(Stone.canvas).buttonStyle(StoneButton()).tint(accent).preferredColorScheme(data.theme.scheme)
        }
    }
}
