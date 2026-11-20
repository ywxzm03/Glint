import ApplicationServices
import AppKit
import CoreGraphics
import CoreImage
import Foundation
import NaturalLanguage
import ScreenCaptureKit
import Security

func makeMacOS() throws -> any MacOS {
    NativeMacOS()
}

public struct CaptureGeometry {
    public let sourceRect: CGRect
    public let pixelWidth: Int
    public let pixelHeight: Int
}

public func captureGeometry(
    local: CGRect,
    screenFrame: CGRect,
    scale: CGFloat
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
    return CaptureGeometry(
        sourceRect: CGRect(
            x: backingRect.minX / scale - screenFrame.minX,
            y: screenFrame.maxY - backingRect.maxY / scale,
            width: backingRect.width / scale,
            height: backingRect.height / scale
        ),
        pixelWidth: Int(backingRect.width),
        pixelHeight: Int(backingRect.height)
    )
}

final class NativeMacOS: MacOS, @unchecked Sendable {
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
            scale: screen.backingScaleFactor
        )
        let configuration = SCStreamConfiguration()
        configuration.sourceRect = geometry.sourceRect
        configuration.width = geometry.pixelWidth
        configuration.height = geometry.pixelHeight
        configuration.pixelFormat = kCVPixelFormatType_32BGRA
        configuration.showsCursor = false
        configuration.capturesAudio = false
        configuration.queueDepth = 1
        configuration.scalesToFit = false

        return try await ScreenFrameCapture.capture(
            filter: filter,
            configuration: configuration
        )
    }

    func detectLanguage(text: String) async throws -> String {
        try Task.checkCancellation()
        guard let language = NLLanguageRecognizer.dominantLanguage(for: text) else {
            throw MacosError.ocrNoText
        }
        return language.rawValue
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

final class ScreenFrameCapture: NSObject, SCStreamOutput, SCStreamDelegate, @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<Image, Error>?
    private var stream: SCStream?
    private var finished = false
    private var timeout: DispatchWorkItem?

    static func capture(filter: SCContentFilter, configuration: SCStreamConfiguration) async throws -> Image {
        let capture = ScreenFrameCapture()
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
        lock.lock()
        self.continuation = continuation
        lock.unlock()
        let queue = DispatchQueue(label: "local.glint.screen-capture")
        let stream = SCStream(filter: filter, configuration: configuration, delegate: self)
        lock.lock()
        self.stream = stream
        lock.unlock()
        let timeout = DispatchWorkItem { [weak self] in
            self?.finish(.failure(MacosError.captureFailed))
        }
        lock.lock()
        self.timeout = timeout
        lock.unlock()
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
        let image = CIImage(cvPixelBuffer: pixelBuffer)
        guard let cgImage = CIContext().createCGImage(image, from: image.extent),
              let png = NSBitmapImageRep(cgImage: cgImage).representation(using: .png, properties: [:]) else {
            finish(.failure(MacosError.captureFailed))
            return
        }
        finish(.success(Image(
            png: png,
            width: cgImage.width,
            height: cgImage.height
        )))
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        finish(.failure(MacosError.captureFailed))
    }

    private func finish(_ result: Result<Image, Error>) {
        lock.lock()
        guard !finished else {
            lock.unlock()
            return
        }
        finished = true
        let continuation = self.continuation
        self.continuation = nil
        let stream = self.stream
        self.stream = nil
        let timeout = self.timeout
        self.timeout = nil
        lock.unlock()
        timeout?.cancel()
        Task {
            try? await stream?.stopCapture()
        }
        continuation?.resume(with: result)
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
