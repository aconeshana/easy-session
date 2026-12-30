import SwiftUI

struct EventPanel:View {
    @ObservedObject var data:Store
    let target:String
    @Environment(\.dismiss) var dismiss
    var packet:Object {data.plan["packet"] as? Object ?? [:]}
    var events:[Object] {packet["events"] as? [Object] ?? []}
    var body:some View {
        VStack(alignment:.leading,spacing:14){
            HStack{
                Label("历史事件",systemImage:"list.bullet.rectangle").font(.title2.bold())
                Spacer()
                Button("清空"){data.eventIDs=[]}
                Button("完成"){dismiss()}.keyboardShortcut(.defaultAction)
            }
            HStack{
                Badge(src:data.target,size:25)
                Text(target).font(.headline)
                Text((packet["caps"] as? Object)?.s(target) ?? "").foregroundStyle(.secondary)
                Spacer()
                Text("已选 \(data.eventIDs.count) / 40").monospacedDigit()
            }
            if packet.number("omitted")>0{Text("仅列最近 300 项，已省略 \(packet.number("omitted")) 项").foregroundStyle(.orange)}
            ScrollView{
                LazyVStack(alignment:.leading,spacing:10){
                    ForEach(events.indices,id:\.self){n in card(events[n])}
                }.padding(.trailing,6)
            }
            Label("仅携带所选历史。命令、原始输出、权限、签名及隐藏推理均不转移。",systemImage:"lock.shield").font(.caption).foregroundStyle(.secondary)
            Text("只允许白名单数值结果。文件名不代表当前状态，技能仅引用本机路径。结构化读取使用新的配对 ID，其他事件以引用显示。").font(.caption).foregroundStyle(.secondary)
        }.padding(22).frame(width:650,height:485).background(Color(nsColor:.windowBackgroundColor))
    }
    func card(_ a:Object)->some View {
        let key=a.number("seq")
        let enabled=a.yes("eligible") && !data.excluded.contains(a.number("index"))
        let native=enabled && a.yes("native") && ["Codex","Claude"].contains(target)
        let selected=data.eventIDs.contains(key)
        return HStack(alignment:.top,spacing:12){
            Toggle("",isOn:Binding(get:{selected},set:{if $0{data.eventIDs.insert(key)}else{data.eventIDs.remove(key)}})).labelsHidden().toggleStyle(.checkbox).disabled(!enabled || (!selected && data.eventIDs.count>=40))
            VStack(alignment:.leading,spacing:7){
                HStack{
                    Text(a.number("round")<0 ? "轮次未知":"源第 \(a.number("round")+1) 轮").font(.caption)
                    if !a.s("parent").isEmpty{Image(systemName:"arrow.turn.down.right");Text("嵌套").font(.caption)}
                    if a["resultSeq"] != nil{Label("已配对",systemImage:"link").font(.caption)}
                    Spacer()
                    Text(enabled ? (native ? "结构化读取":"文字引用"):"仅本机").font(.caption.bold()).foregroundStyle(enabled ? accent:Color.secondary)
                }.foregroundStyle(.secondary)
                Text(verbatim:a.s("label")).font(.callout).textSelection(.enabled)
                if let args=a["args"] as? Object,!args.isEmpty {
                    Text(args.keys.sorted().map{$0+"="+String(args.number($0))}.joined(separator:"   ")).font(.caption.monospaced())
                }
                let refs=[a.s("ref"),a.s("time")].filter{!$0.isEmpty}
                if !refs.isEmpty {Text(verbatim:refs.joined(separator:"   ·   ")).font(.caption.monospaced()).foregroundStyle(.secondary).lineLimit(1)}
            }
        }.padding(12).background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:10))
    }
}
