import SwiftUI

struct EventChoices {
    let events:[Object]
    let target:String
    let excluded:Set<Int>
    func available(_ a:Object)->Bool{
        if ["Claude","Codex","Codex Desktop"].contains(target) && !structured(a){return false}
        guard a.yes("eligible"), !excluded.contains(a.number("index")) else{return false}
        for field in ["userIndex","resultIndex"] where a[field] != nil {
            if a.number(field)<0 || excluded.contains(a.number(field)){return false}
        }
        return true
    }
    func structured(_ a:Object)->Bool{
        return ["Claude","Codex","Codex Desktop"].contains(target) && a["action"] as? Object != nil
    }
    var allowed:[Object]{events.filter(available)}
    var defaults:Set<Int>{
        Set(allowed.lazy.filter(structured).map{$0.number("seq")})
    }
    var reason:String{
        if events.isEmpty{return "未识别到工具、附件或公开摘要"}
        if allowed.isEmpty && ["Claude","Codex","Codex Desktop"].contains(target){return "没有可安全转换的已选配对 · 其余留在本机"}
        if allowed.isEmpty{return events.contains(where:{$0.yes("eligible")}) ? "所属消息未保留或不在预览范围内":"缺少对应消息、有效引用或配对信息"}
        if defaults.isEmpty{return "此目标仅支持这些事件的文字引用，可手动勾选"}
        return ""
    }
}

struct EventPanel:View {
    @ObservedObject var data:Store
    let target:String
    @Environment(\.dismiss) var dismiss
    @State private var page=0
    private let pageSize=60
    var packet:Object {data.plan["packet"] as? Object ?? [:]}
    var events:[Object] {packet["events"] as? [Object] ?? []}
    var choices:EventChoices {EventChoices(events:events,target:target,excluded:data.excluded)}
    var body:some View {
        VStack(alignment:.leading,spacing:14){
            HStack{
                Label("历史事件",systemImage:"list.bullet.rectangle").font(.title2.bold())
                Spacer()
                if !choices.defaults.isEmpty && data.eventIDs != choices.defaults {
                    Button("恢复推荐"){data.eventIDs=choices.defaults}
                }
                Button("清空"){data.eventIDs=[]}
                Button("完成"){dismiss()}.buttonStyle(StoneButton(primary:true)).keyboardShortcut(.defaultAction)
            }
            HStack{
                Badge(src:data.target,size:25)
                Text(target).font(.headline)
                Text((packet["caps"] as? Object)?.s(target) ?? "").foregroundStyle(Stone.muted)
                Spacer()
                Text("可迁入 \(choices.allowed.count) · 已选 \(data.eventIDs.count)").monospacedDigit()
            }
            if !choices.reason.isEmpty {Text(choices.reason).foregroundStyle(Stone.muted)}
            if events.count>pageSize {
                HStack {
                    Button("较新"){page-=1}.disabled(page==0)
                    Spacer()
                    Text("第 \(page+1) / \((events.count+pageSize-1)/pageSize) 页").monospacedDigit()
                    Spacer()
                    Button("较早"){page+=1}.disabled((page+1)*pageSize>=events.count)
                }
            }
            ScrollView{
                LazyVStack(alignment:.leading,spacing:10){
                    ForEach((page*pageSize)..<min(events.count,(page+1)*pageSize),id:\.self){n in card(events[events.count-1-n])}
                }.padding(.trailing,6)
            }.id(page)
            Label(["agy","AG App"].contains(target) ? "仅转交选中事件的文字引用，不重放命令。" : "默认保留可靠配对。敏感或超长结果仅显示本地引用，命令不重放。",systemImage:"lock.shield").font(.caption).foregroundStyle(Stone.muted)
        }.padding(22).frame(width:650,height:485).background(Stone.canvas).buttonStyle(StoneButton()).tint(accent)
    }
    func card(_ a:Object)->some View {
        let key=a.number("seq")
        let enabled=choices.available(a)
        let trace=choices.structured(a)
        let native=enabled && a.yes("native") && ["Codex","Claude"].contains(target)
        let selected=data.eventIDs.contains(key)
        return HStack(alignment:.top,spacing:12){
            Toggle("",isOn:Binding(get:{selected},set:{if $0{data.eventIDs.insert(key)}else{data.eventIDs.remove(key)}})).labelsHidden().toggleStyle(.checkbox).disabled(!enabled)
            VStack(alignment:.leading,spacing:7){
                HStack{
                    Text(a.number("round")<0 ? "轮次未知":"源第 \(a.number("round")+1) 轮").font(.caption)
                    if !a.s("parent").isEmpty{Image(systemName:"arrow.turn.down.right");Text("嵌套").font(.caption)}
                    if a["resultSeq"] != nil || trace{Label("已配对",systemImage:"link").font(.caption)}
                    Spacer()
                    Text(enabled ? (trace ? "原生轨迹" : (native ? "结构化读取":"文字引用")):"仅本机").font(.caption.bold()).foregroundStyle(enabled ? accent:Color.secondary)
                }.foregroundStyle(Stone.muted)
                Text(verbatim:trace ? a.s("label").replacingOccurrences(of:"结果正文省略",with:"安全结果或本地引用") : a.s("label")).font(.callout).textSelection(.enabled)
                if let args=a["args"] as? Object,!args.isEmpty {
                    Text(args.keys.sorted().map{$0+"="+String(args.number($0))}.joined(separator:"   ")).font(.caption.monospaced())
                }
                let refs=[a.s("ref"),a.s("time")].filter{!$0.isEmpty}
                if !refs.isEmpty {Text(verbatim:refs.joined(separator:"   ·   ")).font(.caption.monospaced()).foregroundStyle(Stone.muted).lineLimit(1)}
            }
        }.padding(12).frost(10)
    }
}
