import ApplicationServices
import AppKit
import CoreGraphics
import CoreImage
import Foundation
import ImageIO
import NaturalLanguage
import ScreenCaptureKit
import Security
import UniformTypeIdentifiers

func makeMacOS() throws -> any MacOS {
    NativeMacOS()
}

public struct CaptureGeometry {
    public let sourceRect: CGRect
    public let pixelWidth: Int
    public let pixelHeight: Int
    public let captureScale: Double
}

public func captureGeometry(
    local: CGRect,
    screenFrame: CGRect,
    scale: CGFloat,
    maxEdge: Int = 0
) -> CaptureGeometry {
    let appKitRect = CGRect(
        x: screenFrame.minX + local.minX,
        y: screenFrame.maxY - local.maxY,
        width: local.width,
        height: local.height
    )
    let backingRect = CGRect(
        x: appKitRect.minX * scale,
        y: appKitRect.minY * scale,
        width: appKitRect.width * scale,
        height: appKitRect.height * scale
    ).integral
    let rawWidth = max(1, Int(backingRect.width))
    let rawHeight = max(1, Int(backingRect.height))
    var outWidth = rawWidth
    var outHeight = rawHeight
    var captureScale = 1.0
    if maxEdge > 0 && (rawWidth > maxEdge || rawHeight > maxEdge) {
        captureScale = min(Double(maxEdge) / Double(rawWidth), Double(maxEdge) / Double(rawHeight))
        outWidth = max(1, min(maxEdge, Int((Double(rawWidth) * captureScale).rounded())))
        outHeight = max(1, min(maxEdge, Int((Double(rawHeight) * captureScale).rounded())))
    }
    return CaptureGeometry(
        sourceRect: CGRect(
            x: backingRect.minX / scale - screenFrame.minX,
            y: screenFrame.maxY - backingRect.maxY / scale,
            width: backingRect.width / scale,
            height: backingRect.height / scale
        ),
        pixelWidth: outWidth,
        pixelHeight: outHeight,
        captureScale: captureScale
    )
}

final class NativeMacOS: MacOS, @unchecked Sendable {
    @MainActor private lazy var speechPlayer = TranslationSpeechPlayer()

    @MainActor
    func permissions() -> Permissions {
        Permissions(
            accessibility: AXIsProcessTrusted(),
            screenCapture: CGPreflightScreenCaptureAccess()
        )
    }

    @MainActor
    func requestAccessibility() -> Bool {
        let prompt = kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String
        return AXIsProcessTrustedWithOptions([prompt: true] as CFDictionary)
    }

    @MainActor
    func requestScreenCapture() -> Bool {
        CGRequestScreenCaptureAccess()
    }

    @MainActor
    func frontmostPID() -> Int32 {
        NSWorkspace.shared.frontmostApplication?.processIdentifier ?? 0
    }

    func readSelection(pid: Int32) async throws -> String {
        try Task.checkCancellation()
        guard pid > 0, AXIsProcessTrusted() else {
            throw MacosError.permissionDenied
        }
        let application = AXUIElementCreateApplication(pid_t(pid))
        AXUIElementSetMessagingTimeout(application, 0.5)

        var focusedValue: CFTypeRef?
        guard AXUIElementCopyAttributeValue(
            application,
            kAXFocusedUIElementAttribute as CFString,
            &focusedValue
        ) == .success, let focused = focusedValue else {
            throw MacosError.noSelection
        }
        let focusedElement = focused as! AXUIElement
        var selectedValue: CFTypeRef?
        guard AXUIElementCopyAttributeValue(
            focusedElement,
            kAXSelectedTextAttribute as CFString,
            &selectedValue
        ) == .success, let text = selectedValue as? String, !text.isEmpty else {
            throw MacosError.noSelection
        }
        return text
    }

    func copySelection(pid: Int32) async throws -> String {
        try Task.checkCancellation()
        guard pid > 0, AXIsProcessTrusted() else {
            throw MacosError.permissionDenied
        }
        let pasteboard = NSPasteboard.general
        let snapshot = pasteboardSnapshot(pasteboard)
        let changeCount = pasteboard.changeCount
        guard postCopyShortcut(pid: pid_t(pid)) else {
            throw MacosError.noSelection
        }

        var changed = false
        defer {
            if changed {
                restorePasteboard(pasteboard, snapshot: snapshot)
            }
        }
        let deadline = Date().addingTimeInterval(0.6)
        while Date() < deadline {
            try Task.checkCancellation()
            if pasteboard.changeCount != changeCount {
                changed = true
                guard let text = pasteboard.string(forType: .string), !text.isEmpty else {
                    throw MacosError.noSelection
                }
                return text
            }
            Thread.sleep(forTimeInterval: 0.01)
        }
        throw MacosError.noSelection
    }

    func captureRegion(region: Region) async throws -> Image {
        try Task.checkCancellation()
        guard CGPreflightScreenCaptureAccess() else {
            throw MacosError.permissionDenied
        }
        let content: SCShareableContent
        do {
            content = try await SCShareableContent.excludingDesktopWindows(
                false,
                onScreenWindowsOnly: true
            )
        } catch {
            throw MacosError.captureFailed
        }
        guard let display = content.displays.first(where: { $0.displayID == region.displayID }) else {
            throw MacosError.captureFailed
        }
        let currentPID = ProcessInfo.processInfo.processIdentifier
        let ownWindows = content.windows.filter {
            $0.owningApplication?.processID == currentPID
        }
        let filter = SCContentFilter(display: display, excludingWindows: ownWindows)
        guard let screen = NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?
                .uint32Value == region.displayID
        }) else {
            throw MacosError.captureFailed
        }
        let localRect = CGRect(
            x: region.x,
            y: region.y,
            width: region.width,
            height: region.height
        )
        let geometry = captureGeometry(
            local: localRect,
            screenFrame: screen.frame,
            scale: screen.backingScaleFactor,
            maxEdge: region.maxEdge
        )
        let configuration = SCStreamConfiguration()
        configuration.sourceRect = geometry.sourceRect
        configuration.width = geometry.pixelWidth
        configuration.height = geometry.pixelHeight
        configuration.pixelFormat = kCVPixelFormatType_32BGRA
        configuration.showsCursor = false
        configuration.capturesAudio = false
        configuration.queueDepth = 1
        configuration.scalesToFit = geometry.captureScale < 1.0

        return try await ScreenFrameCapture.capture(
            filter: filter,
            configuration: configuration,
            captureScale: geometry.captureScale
        )
    }

    func detectLanguage(text: String) async throws -> String {
        try Task.checkCancellation()
        guard let language = NLLanguageRecognizer.dominantLanguage(for: text) else {
            throw MacosError.ocrNoText
        }
        return language.rawValue
    }

    func speak(text: String, language: String) -> AsyncThrowingStream<Bool, Error> {
        AsyncThrowingStream { continuation in
            let id = UUID()
            let start = Task { @MainActor in
                guard !Task.isCancelled else { return }
                speechPlayer.play(id: id, text: text, language: language, continuation: continuation)
            }
            continuation.onTermination = { [weak self] reason in
                guard case .cancelled = reason else { return }
                start.cancel()
                Task { @MainActor in self?.speechPlayer.cancel(id: id) }
            }
        }
    }

    func readCredential(service: String, account: String) async throws -> Data {
        var query = baseKeychainQuery(service: service, account: account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        guard status == errSecSuccess, let data = result as? Data else {
            throw MacosError.credential
        }
        return data
    }

    func writeCredential(service: String, account: String, data: Data) async throws {
        let query = baseKeychainQuery(service: service, account: account)
        let attributes = [kSecValueData as String: data]
        let update = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if update == errSecSuccess {
            return
        }
        guard update == errSecItemNotFound else {
            throw MacosError.credential
        }
        var insert = baseKeychainQuery(service: service, account: account)
        insert[kSecValueData as String] = data
        guard SecItemAdd(insert as CFDictionary, nil) == errSecSuccess else {
            throw MacosError.credential
        }
    }

    func deleteCredential(service: String, account: String) async throws {
        let query = baseKeychainQuery(service: service, account: account)
        let status = SecItemDelete(
            query as CFDictionary
        )
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw MacosError.credential
        }
    }

    func close() throws {}

    private func baseKeychainQuery(service: String, account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
    }
}

private struct PasteboardItemSnapshot {
    let values: [(NSPasteboard.PasteboardType, Data)]
}

private func pasteboardSnapshot(_ pasteboard: NSPasteboard) -> [PasteboardItemSnapshot] {
    (pasteboard.pasteboardItems ?? []).map { item in
        PasteboardItemSnapshot(values: item.types.compactMap { type in
            item.data(forType: type).map { (type, $0) }
        })
    }
}

private func restorePasteboard(_ pasteboard: NSPasteboard, snapshot: [PasteboardItemSnapshot]) {
    pasteboard.clearContents()
    let items = snapshot.map { itemSnapshot in
        let item = NSPasteboardItem()
        for (type, data) in itemSnapshot.values {
            _ = item.setData(data, forType: type)
        }
        return item
    }
    if !items.isEmpty {
        pasteboard.writeObjects(items)
    }
}

private func postCopyShortcut(pid: pid_t) -> Bool {
    guard
        let source = CGEventSource(stateID: .hidSystemState),
        let down = CGEvent(keyboardEventSource: source, virtualKey: 0x08, keyDown: true),
        let up = CGEvent(keyboardEventSource: source, virtualKey: 0x08, keyDown: false)
    else {
        return false
    }
    down.flags = .maskCommand
    up.flags = .maskCommand
    down.postToPid(pid)
    Thread.sleep(forTimeInterval: 0.005)
    up.postToPid(pid)
    return true
}

public enum CapturePhase {
    case idle
    case starting
    case encoding
    case finished
}

public final class CaptureLifecycle<Continuation, StreamHandle>: @unchecked Sendable {
    private let lock = NSLock()
    private var phase: CapturePhase = .idle
    private var continuation: Continuation?
    private var stream: StreamHandle?
    private var timeout: DispatchWorkItem?

    public init() {}

    public func start(continuation: Continuation, timeout: DispatchWorkItem?) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard phase == .idle else {
            timeout?.cancel()
            return false
        }
        phase = .starting
        self.continuation = continuation
        self.timeout = timeout
        return true
    }

    public func attachStream(_ stream: StreamHandle) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard phase == .starting else {
            return false
        }
        self.stream = stream
        return true
    }

    public func isFinished() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        return phase == .finished
    }

    public func beginEncoding() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard phase == .starting else {
            return false
        }
        phase = .encoding
        return true
    }

    public func finish() -> (continuation: Continuation?, stream: StreamHandle?, timeout: DispatchWorkItem?) {
        lock.lock()
        guard phase != .finished else {
            lock.unlock()
            return (nil, nil, nil)
        }
        phase = .finished
        let continuation = self.continuation
        self.continuation = nil
        let stream = self.stream
        self.stream = nil
        let timeout = self.timeout
        self.timeout = nil
        lock.unlock()
        return (continuation, stream, timeout)
    }
}

private func encodePNGData(from cgImage: CGImage) -> Data? {
    let data = NSMutableData()
    guard let destination = CGImageDestinationCreateWithData(
        data as CFMutableData,
        UTType.png.identifier as CFString,
        1,
        nil
    ) else {
        return nil
    }
    CGImageDestinationAddImage(destination, cgImage, nil)
    guard CGImageDestinationFinalize(destination) else {
        return nil
    }
    return data as Data
}

final class ScreenFrameCapture: NSObject, SCStreamOutput, SCStreamDelegate, @unchecked Sendable {
    private static let sharedCIContext = CIContext(options: [.cacheIntermediates: false])

    private let lifecycle = CaptureLifecycle<CheckedContinuation<Image, Error>, SCStream>()
    private let captureScale: Double

    init(captureScale: Double) {
        self.captureScale = captureScale
    }

    static func capture(
        filter: SCContentFilter,
        configuration: SCStreamConfiguration,
        captureScale: Double
    ) async throws -> Image {
        let capture = ScreenFrameCapture(captureScale: captureScale)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                capture.start(filter: filter, configuration: configuration, continuation: continuation)
            }
        } onCancel: {
            capture.finish(.failure(MacosError.captureCancelled))
        }
    }

    private func start(
        filter: SCContentFilter,
        configuration: SCStreamConfiguration,
        continuation: CheckedContinuation<Image, Error>
    ) {
        let timeout = DispatchWorkItem { [weak self] in
            self?.finish(.failure(MacosError.captureFailed))
        }
        guard lifecycle.start(continuation: continuation, timeout: timeout) else {
            continuation.resume(throwing: MacosError.captureCancelled)
            return
        }
        let queue = DispatchQueue(label: "local.glint.screen-capture")
        let stream = SCStream(filter: filter, configuration: configuration, delegate: self)
        guard lifecycle.attachStream(stream) else {
            return
        }
        DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + 5, execute: timeout)
        do {
            try stream.addStreamOutput(
                self,
                type: .screen,
                sampleHandlerQueue: queue
            )
            Task {
                do {
                    try await stream.startCapture()
                    if self.lifecycle.isFinished() {
                        try? await stream.stopCapture()
                    }
                } catch {
                    self.finish(.failure(MacosError.captureFailed))
                }
            }
        } catch {
            finish(.failure(MacosError.captureFailed))
        }
    }

    func stream(
        _ stream: SCStream,
        didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
        of type: SCStreamOutputType
    ) {
        guard type == .screen, sampleBuffer.isValid,
              CMSampleBufferDataIsReady(sampleBuffer),
              frameIsComplete(sampleBuffer),
              let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else {
            return
        }
        guard lifecycle.beginEncoding() else {
            return
        }
        let encoded: Image? = autoreleasepool {
            let image = CIImage(cvPixelBuffer: pixelBuffer)
            guard let cgImage = Self.sharedCIContext.createCGImage(image, from: image.extent),
                  let png = encodePNGData(from: cgImage) else {
                return nil
            }
            return Image(
                png: png,
                width: cgImage.width,
                height: cgImage.height,
                captureScale: captureScale
            )
        }
        guard let encoded else {
            finish(.failure(MacosError.captureFailed))
            return
        }
        finish(.success(encoded))
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        finish(.failure(MacosError.captureFailed))
    }

    private func finish(_ result: Result<Image, Error>) {
        let done = lifecycle.finish()
        done.timeout?.cancel()
        if let stream = done.stream {
            Task {
                try? await stream.stopCapture()
            }
        }
        done.continuation?.resume(with: result)
    }

    private func frameIsComplete(_ sampleBuffer: CMSampleBuffer) -> Bool {
        guard let attachments = CMSampleBufferGetSampleAttachmentsArray(
            sampleBuffer,
            createIfNecessary: false
        ) as? [[SCStreamFrameInfo: Any]],
            let rawStatus = attachments.first?[.status] as? Int,
            let status = SCFrameStatus(rawValue: rawStatus) else {
            return false
        }
        return status == .complete
    }
}
