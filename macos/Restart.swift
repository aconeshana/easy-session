import AppKit

// There is no cross-process task inventory in a fresh app-server. Only a
// human checking the live desktop can attest that all tasks are complete.
@MainActor enum DesktopRestart {
    enum Failure: String, Error {
        case busy = "请先确认所有任务已结束"
        case changed = "应用状态有变化，请重新核对"
        case refused = "应用拒绝退出，请在应用内确认"
        case timeout = "仍在运行，请检查退出提示"
        case launch = "未能重新打开，请手动启动"
    }
    static func restart(_ app:NSRunningApplication,checked:Bool) async throws -> pid_t {
        guard checked else{throw Failure.busy}
        guard let id=app.bundleIdentifier,let url=app.bundleURL,!app.isTerminated,
              NSRunningApplication.runningApplications(withBundleIdentifier:id).count==1 else{throw Failure.changed}
        let old=app.processIdentifier
        guard app.terminate() else{throw Failure.refused}
        for _ in 0..<100 {
            if app.isTerminated {break}
            try await Task.sleep(for:.milliseconds(200))
        }
        guard app.isTerminated else{throw Failure.timeout}
        if NSRunningApplication.runningApplications(withBundleIdentifier:id).isEmpty {
            guard NSWorkspace.shared.open(url) else{throw Failure.launch}
        }
        for _ in 0..<75 {
            if let next=NSRunningApplication.runningApplications(withBundleIdentifier:id).first,
               next.isFinishedLaunching,!next.isTerminated,next.bundleURL==url,next.processIdentifier != old {
                return next.processIdentifier
            }
            try await Task.sleep(for:.milliseconds(200))
        }
        throw Failure.launch
    }
}
