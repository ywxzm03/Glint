import CoreGraphics
import Foundation
import Macos

func require(_ condition: @autoclosure () -> Bool, _ message: String) {
    if !condition() {
        FileHandle.standardError.write(Data((message + "\n").utf8))
        exit(1)
    }
}

let geometry = captureGeometry(
    local: CGRect(x: 10, y: 20, width: 100, height: 50),
    screenFrame: CGRect(x: 0, y: 0, width: 1440, height: 900),
    scale: 2
)
require(geometry.sourceRect == CGRect(x: 10, y: 20, width: 100, height: 50), "source rect conversion")
require(geometry.pixelWidth == 200 && geometry.pixelHeight == 100, "pixel size conversion")

let fractional = captureGeometry(
    local: CGRect(x: 10.25, y: 20.5, width: 100.5, height: 50.25),
    screenFrame: CGRect(x: 0, y: 0, width: 1512, height: 982),
    scale: 2
)
require(fractional.sourceRect.minX == 10, "fractional source origin")
require(fractional.sourceRect.maxX == 111, "fractional source width")
require(fractional.pixelWidth == 202, "fractional pixel width")
require(fractional.captureScale == 1.0, "unscaled captureScale should be 1.0")

let scaled5K = captureGeometry(
    local: CGRect(x: 0, y: 0, width: 2560, height: 1440),
    screenFrame: CGRect(x: 0, y: 0, width: 2560, height: 1440),
    scale: 2,
    maxEdge: 2048
)
require(scaled5K.pixelWidth == 2048 && scaled5K.pixelHeight == 1152, "5K scaled dimensions")
require(abs(scaled5K.captureScale - 0.4) < 1e-6, "5K captureScale should be 0.4")

// State machine stress checks for ScreenFrameCapture lifecycle.
for _ in 0..<200 {
    // 1. Cancel before start must never start stream and must resume once.
    let earlyCancel = CaptureLifecycle<Int, Int>()
    let cancelRes = earlyCancel.finish()
    require(cancelRes.continuation == nil && cancelRes.stream == nil, "early cancel has no continuation")
    let startRes = earlyCancel.start(continuation: 1, timeout: nil)
    require(!startRes, "start after early cancel must not proceed")

    // 2. Concurrent start / attachStream / cancel must never leak stream or double-resume.
    let race = CaptureLifecycle<Int, Int>()
    let group = DispatchGroup()
    let lock = NSLock()
    var resumeCount = 0
    var stoppedStreams: [Int] = []

    group.enter()
    DispatchQueue.global().async {
        defer { group.leave() }
        if race.start(continuation: 1, timeout: nil) {
            if !race.attachStream(42) {
                lock.lock(); stoppedStreams.append(42); lock.unlock()
                return
            }
            if race.beginEncoding() {
                let done = race.finish()
                lock.lock()
                if done.continuation != nil { resumeCount += 1 }
                if let s = done.stream { stoppedStreams.append(s) }
                lock.unlock()
            }
        } else {
            lock.lock(); resumeCount += 1; lock.unlock()
        }
    }

    group.enter()
    DispatchQueue.global().async {
        defer { group.leave() }
        let done = race.finish()
        lock.lock()
        if done.continuation != nil { resumeCount += 1 }
        if let s = done.stream { stoppedStreams.append(s) }
        lock.unlock()
    }

    group.wait()
    require(resumeCount == 1, "race must resume exactly once, got \(resumeCount)")
    require(stoppedStreams.count <= 1, "stream must be stopped at most once")

    // 3. Only first frame can claim encoding.
    let frames = CaptureLifecycle<Int, Int>()
    require(frames.start(continuation: 1, timeout: nil) && frames.attachStream(99), "frames setup")
    require(frames.beginEncoding(), "first frame should claim encoding")
    require(!frames.beginEncoding(), "second frame must be dropped")
    let done = frames.finish()
    require(done.continuation == 1 && done.stream == 99, "normal finish releases continuation and stream")
    let dup = frames.finish()
    require(dup.continuation == nil && dup.stream == nil, "duplicate finish is ignored")
}
