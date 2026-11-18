import ApplicationServices
import AppKit
import CoreGraphics
import CoreImage
import Foundation
import NaturalLanguage
import ScreenCaptureKit
import Security
import Translation
import Vision

func makeMacOS() throws -> any MacOS {
    NativeMacOS()
}

public func backingPixelRect(local: CGRect, screenFrame: CGRect, scale: CGFloat) -> CGRect {
    CGRect(
        x: (screenFrame.minX + local.minX) * scale,
        y: (screenFrame.maxY - local.minY - local.height) * scale,
        width: local.width * scale,
        height: local.height * scale
    ).integral
}

public func topLeftUnitRect(_ boundingBox: CGRect) -> CGRect {
    CGRect(
        x: boundingBox.minX,
        y: 1 - boundingBox.maxY,
        width: boundingBox.width,
        height: boundingBox.height
    )
}

public func makeOCRResult(_ lines: [OCRLine]) -> OCRResult {
    OCRResult(text: lines.map(\.text).joined(separator: "\n"), lines: lines)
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
        let scale = NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?
                .uint32Value == region.displayID
        })?.backingScaleFactor ?? NSScreen.main?.backingScaleFactor ?? 1
        let localRect = CGRect(
            x: region.x,
            y: region.y,
            width: region.width,
            height: region.height
        )
        let configuration = SCStreamConfiguration()
        configuration.sourceRect = localRect
        configuration.width = Int((localRect.width * scale).rounded())
        configuration.height = Int((localRect.height * scale).rounded())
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

    func recognize(
        png: Data,
        width: Int,
        height: Int,
        language: String
    ) async throws -> OCRResult {
        try Task.checkCancellation()
        guard !png.isEmpty, let bitmap = NSBitmapImageRep(data: png),
              let image = bitmap.cgImage else {
            throw MacosError.captureFailed
        }
        guard bitmap.pixelsWide == width, bitmap.pixelsHigh == height else {
            throw MacosError.captureFailed
        }

        let request = VNRecognizeTextRequest()
        request.recognitionLevel = .accurate
        request.usesLanguageCorrection = true
        request.automaticallyDetectsLanguage = language.isEmpty || language == "auto"
        if !request.automaticallyDetectsLanguage {
            request.recognitionLanguages = [language]
        }
        try VNImageRequestHandler(cgImage: image, orientation: .up).perform([request])
        try Task.checkCancellation()

        let lines = (request.results ?? []).compactMap { observation -> OCRLine? in
            guard let candidate = observation.topCandidates(1).first else {
                return nil
            }
            let rect = topLeftUnitRect(observation.boundingBox)
            return OCRLine(
                text: candidate.string,
                x: rect.minX,
                y: rect.minY,
                width: rect.width,
                height: rect.height,
                confidence: Double(candidate.confidence)
            )
        }
        if lines.isEmpty {
            throw MacosError.ocrNoText
        }
        return makeOCRResult(lines)
    }

    func ocrLanguages() async throws -> [String] {
        try VNRecognizeTextRequest.supportedRecognitionLanguages(
            for: .accurate,
            revision: VNRecognizeTextRequestRevision3
        )
    }

    func detectLanguage(text: String) async throws -> String {
        try Task.checkCancellation()
        guard let language = NLLanguageRecognizer.dominantLanguage(for: text) else {
            throw MacosError.ocrNoText
        }
        return language.rawValue
    }

    func translateText(text: String, source: String, target: String) async throws -> String {
        try Task.checkCancellation()
        guard #available(macOS 26.0, *) else {
            throw MacosError.translationUnavailable
        }
        let sourceLanguage = Locale.Language(identifier: source)
        let targetLanguage = Locale.Language(identifier: target)
        let availability = LanguageAvailability()
        guard await availability.status(from: sourceLanguage, to: targetLanguage) == .installed else {
            throw MacosError.translationUnavailable
        }
        let session = TranslationSession(
            installedSource: sourceLanguage,
            target: targetLanguage
        )
        let response = try await session.translate(text)
        try Task.checkCancellation()
        guard !response.targetText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw MacosError.translationUnavailable
        }
        return response.targetText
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
        var insert = query
        insert[kSecValueData as String] = data
        guard SecItemAdd(insert as CFDictionary, nil) == errSecSuccess else {
            throw MacosError.credential
        }
    }

    func deleteCredential(service: String, account: String) async throws {
        let status = SecItemDelete(
            baseKeychainQuery(service: service, account: account) as CFDictionary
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
