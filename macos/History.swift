import SwiftUI
import AppKit

// A native mixed checkbox. Selecting a partial range restores every message.
struct MessageSelection:View {
    let total:Int
    @Binding var excluded:Set<Int>
    static func state(total:Int,excluded:Set<Int>)->NSControl.StateValue{
        if total==0 || excluded.count==total{return .off}
        return excluded.isEmpty ? .on:.mixed
    }
    static func toggled(total:Int,excluded:Set<Int>)->Set<Int>{
        state(total:total,excluded:excluded) == .on ? Set(0..<total):[]
    }
    var body:some View{
        HStack(spacing:6){
            Check(state:Self.state(total:total,excluded:excluded),enabled:total>0){
                excluded=Self.toggled(total:total,excluded:excluded)
            }.frame(width:18,height:18)
            Text("保留 \(total-excluded.count) / \(total) 条消息").font(.headline).monospacedDigit()
        }.help("全选或取消全选")
    }
    private struct Check:NSViewRepresentable{
        let state:NSControl.StateValue
        let enabled:Bool
        let toggle:()->Void
        final class Coordinator:NSObject {
            var perform:()->Void
            init(_ perform:@escaping()->Void){self.perform=perform}
            @objc func clicked(){perform()}
        }
        func makeCoordinator()->Coordinator{Coordinator(toggle)}
        func makeNSView(context:Context)->NSButton{
            let b=NSButton(checkboxWithTitle:"",target:context.coordinator,action:#selector(Coordinator.clicked))
            b.allowsMixedState=true
            b.setAccessibilityLabel("全选消息")
            return b
        }
        func updateNSView(_ b:NSButton,context:Context){
            context.coordinator.perform=toggle;b.state=state;b.isEnabled=enabled
        }
    }
}


private struct Piece {
    var kind:String
    var text:String
    var cells:[[String]]=[]
    static func parse(_ raw:String)->[Piece] {
        let lines=raw.replacingOccurrences(of:"\r\n",with:"\n").components(separatedBy:"\n")
        var out=[Piece](),i=0
        func columns(_ line:String)->[String] {
            line.trimmingCharacters(in:CharacterSet(charactersIn:"| ")).components(separatedBy:"|").map{$0.trimmingCharacters(in:.whitespaces)}
        }
        while i<lines.count {
            let line=lines[i],t=line.trimmingCharacters(in:.whitespaces)
            i+=1
            if t.hasPrefix("~~~") || t.hasPrefix("```") {
                let fence=String(t.prefix(3))
                var body=[String]()
                while i<lines.count && !lines[i].trimmingCharacters(in:.whitespaces).hasPrefix(fence) {body.append(lines[i]);i+=1}
                i+=1
                out.append(Piece(kind:"code",text:body.joined(separator:"\n")))
            } else if line.contains("|") && i<lines.count && lines[i].contains("|") && columns(lines[i]).allSatisfy({$0.range(of:"^:?-{2,}:?$",options:.regularExpression) != nil}) {
                var rows=[columns(line)]
                i+=1
                while i<lines.count && lines[i].contains("|"){rows.append(columns(lines[i]));i+=1}
                out.append(Piece(kind:"table",text:"",cells:rows))
            } else if t.hasPrefix(">") {out.append(Piece(kind:"quote",text:String(t.dropFirst())))}
            else if t.range(of:"^#{1,6} ",options:.regularExpression) != nil {out.append(Piece(kind:"title",text:String(t.drop(while:{$0=="#"}).dropFirst())))}
            else if t.hasPrefix("- ") || t.hasPrefix("* "){out.append(Piece(kind:"list",text:String(t.dropFirst(2))))}
            else {out.append(Piece(kind:"line",text:line))}
        }
        return out
    }
}
struct Readable:View {
    let source:String
    init(_ s:String){source=s}
    func inline(_ s:String)->Text {
        var a=(try? AttributedString(markdown:s,options:.init(interpretedSyntax:.inlineOnlyPreservingWhitespace))) ?? AttributedString(s)
        a.link=nil
        return Text(a)
    }
    var body:some View {
        let parts=Piece.parse(source)
        VStack(alignment:.leading,spacing:5){
            ForEach(parts.indices,id:\.self){i in
                let p=parts[i]
                switch p.kind {
                case "title":inline(p.text).font(.headline).padding(.top,3)
                case "list":HStack(alignment:.firstTextBaseline){Text("•").foregroundStyle(accent);inline(p.text)}
                case "quote":HStack{Rectangle().fill(accent).frame(width:3);inline(p.text).foregroundStyle(Stone.muted)}.fixedSize(horizontal:false,vertical:true)
                case "code":ScrollView(.horizontal){Text(verbatim:p.text).font(.system(.callout,design:.monospaced)).fixedSize().padding(12)}.frost(8)
                case "table":ScrollView(.horizontal){
                    Grid(alignment:.leading,horizontalSpacing:20,verticalSpacing:6){
                        ForEach(p.cells.indices,id:\.self){j in
                            GridRow{ForEach(p.cells[j].indices,id:\.self){k in inline(p.cells[j][k]).fontWeight(j==0 ? .semibold:.regular).fixedSize()}}
                            if j==0{Divider().gridCellUnsizedAxes(.horizontal)}
                        }
                    }.padding(10)
                }.frost(8)
                default:if p.text.isEmpty{Color.clear.frame(height:3)}else{inline(p.text)}
                }
            }
        }.textSelection(.enabled).lineSpacing(3).frame(maxWidth:.infinity,alignment:.leading)
    }
}
struct ReviewTimeline:View {
    @ObservedObject var data:Store
    let items:[[String]]
    @State var expanded:Set<Int>=[]
    init(data:Store,items:[[String]]){
        self.data=data
        self.items=items
        _expanded=State(initialValue:Set(items.indices.last(where:{items[$0][0]=="user"}).map{[$0]} ?? []))
    }
    var groups:[Range<Int>] {
        let starts=items.indices.filter{items[$0][0]=="user"}
        return starts.indices.map{starts[$0]..<($0+1<starts.count ? starts[$0+1]:items.count)}
    }
    func binding(_ indices:Range<Int>)->Binding<Bool>{
        Binding(get:{indices.allSatisfy{!data.excluded.contains($0)}},set:{if $0{data.excluded.subtract(indices)}else{data.excluded.formUnion(indices)}})
    }
    func message(_ i:Int)->some View {
        let user=items[i][0]=="user"
        return HStack(alignment:.top,spacing:10){
            Toggle("",isOn:binding(i..<(i+1))).labelsHidden().toggleStyle(.checkbox).help("保留此消息")
            VStack(alignment:.leading,spacing:6){
                Text(user ? "用户":"助手 / 摘要").font(.caption.bold()).foregroundStyle(user ? accent:Color.secondary)
                Readable(Inspector(data:data).readable(items[i][1])).opacity(data.excluded.contains(i) ? 0.46:1)
            }
        }
    }
    var body:some View {
        let ranges=groups
        if ranges.isEmpty {
            ContentUnavailableView("没有可迁移的消息",systemImage:"text.bubble")
        } else {
        ScrollViewReader { scroll in
        VStack(spacing:8) {
        ScrollView {
            LazyVStack(alignment:.leading,spacing:16){
                ForEach(ranges.indices,id:\.self){n in
                    let range=ranges[n],i=range.lowerBound
                    let count=range.filter{!data.excluded.contains($0)}.count
                    VStack(alignment:.leading,spacing:12){
                        HStack {
                            Text("第 \(n+1) 轮").font(.headline)
                            Spacer()
                            Text("\(count) / \(range.count)").foregroundStyle(Stone.muted)
                            Button(count>0 ? "排除此轮":"恢复此轮"){binding(range).wrappedValue=count==0}.buttonStyle(.borderless)
                        }
                        message(i)
                        if range.count>1 {
                            DisclosureGroup(isExpanded:Binding(get:{expanded.contains(i)},set:{if $0{expanded.insert(i)}else{expanded.remove(i)}})){
                                LazyVStack(alignment:.leading,spacing:12){
                                    ForEach((i+1)..<range.upperBound,id:\.self){j in message(j)}
                                }.padding(.top,8)
                            }label:{Label("助手与摘要   \(range.count-1) 条",systemImage:"text.bubble").font(.callout.weight(.medium))}
                            .padding(12).frost(8)
                        }
                    }.padding(16).frost(14).id(n)
                }
            }.padding(.trailing,6)
        }.task {
            await Task.yield()
            scroll.scrollTo(ranges.count-1,anchor:.bottom)
            try? await Task.sleep(for:.milliseconds(120))
            if !Task.isCancelled{scroll.scrollTo(ranges.count-1,anchor:.bottom)}
        }
        HStack {
            Button("最旧",systemImage:"arrow.up"){scroll.scrollTo(0,anchor:.top)}
            Button("最新",systemImage:"arrow.down"){scroll.scrollTo(ranges.count-1,anchor:.bottom)}
            Spacer()
            Text("共 \(ranges.count) 轮").font(.caption).foregroundStyle(Stone.muted)
        }.controlSize(.small)
        }
        }
        }
    }
}
