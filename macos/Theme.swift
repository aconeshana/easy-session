import SwiftUI
import AppKit

enum AppTheme: String, CaseIterable {
    case system, light, dark
    var title: String {
        switch self {
        case .system: return "跟随系统"
        case .light: return "浅色"
        case .dark: return "深色"
        }
    }
    var symbol: String {
        switch self {
        case .system: return "circle.lefthalf.filled"
        case .light: return "sun.max"
        case .dark: return "moon"
        }
    }
    var scheme: ColorScheme? {
        self == .system ? nil : self == .dark ? .dark : .light
    }
    @MainActor func apply() {
        NSApp.appearance = self == .system ? nil : NSAppearance(named:self == .dark ? .darkAqua : .aqua)
    }

    // Gallery tests use a disposable suite and never change the installed preference.
    static let galleryDomain: String? = {
        guard CommandLine.arguments.contains("--gallery"),
              let token=ProcessInfo.processInfo.environment["EASYSESSION_GALLERY_ID"],
              let id=UUID(uuidString:token) else{return nil}
        return "local.sessionrelay.gallery."+id.uuidString
    }()
    static var preferences:UserDefaults? {
        if let domain=galleryDomain {return UserDefaults(suiteName:domain)}
        return CommandLine.arguments.contains("--gallery") ? nil:UserDefaults.standard
    }
    static var saved:AppTheme {
        AppTheme(rawValue:preferences?.string(forKey:"appearanceMode") ?? "") ?? .system
    }
}

struct ThemeMenu:View {
    @Binding var choice: AppTheme
    var body: some View {
        Menu {
            Picker("外观",selection:$choice) {
                ForEach(AppTheme.allCases,id:\.self) { mode in
                    Label(mode.title,systemImage:mode.symbol).tag(mode)
                }
            }.pickerStyle(.inline)
        } label: {
            Label(choice.title,systemImage:choice.symbol)
                .font(.callout).padding(.vertical,4)
        }.menuStyle(.borderlessButton).fixedSize()
            .accessibilityLabel("外观").accessibilityValue(choice.title)
            .help("切换外观 · "+choice.title)
    }
}

// Ink for text and selection, slate for a single primary action, porcelain
// for local surfaces. Keep actual material compositing off scrolling rows.
enum Stone {
    static func adaptive(_ light:Int, _ dark:Int, contrast:(Int,Int)? = nil) -> Color {
        Color(nsColor:NSColor(name:nil) { appearance in
            let darkMode = appearance.bestMatch(from:[.darkAqua,.aqua]) == .darkAqua
            let high = appearance.bestMatch(from:[.accessibilityHighContrastAqua,.accessibilityHighContrastDarkAqua,.aqua,.darkAqua])
            let pair = (high == .accessibilityHighContrastAqua || high == .accessibilityHighContrastDarkAqua) ? contrast ?? (light,dark) : (light,dark)
            let rgb = darkMode ? pair.1 : pair.0
            return NSColor(srgbRed:CGFloat(rgb >> 16)/255,green:CGFloat((rgb >> 8)&255)/255,blue:CGFloat(rgb&255)/255,alpha:1)
        })
    }
    static let ink = adaptive(0x425580,0xb6caff,contrast:(0x192a50,0xe1eaff))
    static let action = adaptive(0x42547d,0xb2c6f3,contrast:(0x192a50,0xe1eaff))
    static let onAction = adaptive(0xffffff,0x15203a)
    static let canvas = adaptive(0xf1f3f7,0x1c1e24)
    static let card = adaptive(0xfefeff,0x292c34)
    static let success = adaptive(0x276847,0x8ed5ac)
    static let waiting = adaptive(0x925214,0xffc47d)
    static let muted = adaptive(0x586171,0xc0c7d3)
}
let accent = Stone.ink

private struct Frost: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) var solid
    @Environment(\.colorSchemeContrast) var contrast
    let radius: CGFloat
    var selected = false
    var hover = false
    var material = false
    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius:radius,style:.continuous)
        let clear = !solid && contrast == .standard
        content.background {
            if clear && material {
                shape.fill(.thinMaterial)
            } else {
                shape.fill(Stone.card.opacity(clear ? 0.84 : 1))
            }
            shape.fill(Stone.ink.opacity(selected ? 0.13 : hover ? 0.055 : 0))
        }.overlay {
            shape.strokeBorder(selected ? Stone.ink : Color.primary.opacity(contrast == .increased ? 0.55 : hover ? 0.24 : 0.105),lineWidth:selected ? 1.3:1)
                .allowsHitTesting(false)
        }
    }
}
extension View {
    func frost(_ radius:CGFloat = 10, selected:Bool = false, hover:Bool = false, material:Bool = false) -> some View {
        modifier(Frost(radius:radius,selected:selected,hover:hover,material:material))
    }
}

struct StoneButton: ButtonStyle {
    var primary = false
    func makeBody(configuration: Configuration) -> some View {
        Face(configuration:configuration,primary:primary)
    }
    private struct Face: View {
        let configuration: ButtonStyle.Configuration
        let primary: Bool
        @Environment(\.controlSize) var size
        @Environment(\.isEnabled) var enabled
        @Environment(\.isFocused) var focused
        @State private var hovered = false
        var body: some View {
            let prominent = primary && enabled
            let shape = RoundedRectangle(cornerRadius:8,style:.continuous)
            let label = configuration.label.fontWeight(primary ? .semibold : .medium)
                .foregroundStyle(!enabled ? Color.secondary : configuration.role == .destructive ? .red : prominent ? Stone.onAction : Color.primary)
                .padding(.horizontal, size == .large ? 17:10)
                .padding(.vertical, size == .large ? 8:5)
                .contentShape(shape)
            Group {
                if prominent {
                    label.background(Stone.action,in:shape)
                        .overlay(shape.fill(Stone.onAction.opacity(configuration.isPressed ? 0.16 : hovered ? 0.07 : 0)).allowsHitTesting(false))
                } else {
                    label.frost(8,hover:enabled && (hovered || configuration.isPressed))
                        .background(configuration.isPressed ? Stone.ink.opacity(0.18) : .clear,in:shape)
                }
            }
            .overlay { if focused { shape.inset(by:-2).stroke(Color(nsColor:.keyboardFocusIndicatorColor),lineWidth:2).allowsHitTesting(false) } }
            .onHover { hovered = $0 }
        }
    }
}
