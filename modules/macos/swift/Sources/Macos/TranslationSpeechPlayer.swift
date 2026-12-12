import AVFoundation
import Foundation

@MainActor
final class TranslationSpeechPlayer: NSObject, AVSpeechSynthesizerDelegate {
    typealias Continuation = AsyncThrowingStream<Bool, Error>.Continuation

    private struct Playback {
        let id: UUID
        let utterance: AVSpeechUtterance
        let continuation: Continuation
    }

    private let synthesizer = AVSpeechSynthesizer()
    private var current: Playback?
    private var startupTimeout: Task<Void, Never>?

    override init() {
        super.init()
        synthesizer.delegate = self
    }

    func play(id: UUID, text: String, language: String, continuation: Continuation) {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            continuation.finish(throwing: MacosError.speechPlayback)
            return
        }
        if let previous = current {
            cancel(id: previous.id)
        }

        let utterance = AVSpeechUtterance(string: text)
        utterance.voice = AVSpeechSynthesisVoice(language: language) ?? AVSpeechSynthesisVoice(language: nil)
        current = Playback(id: id, utterance: utterance, continuation: continuation)
        // The synthesizer does not report a startup error through its delegate.
        startupTimeout = Task { [weak self] in
            try? await Task.sleep(for: .seconds(8))
            guard !Task.isCancelled, let self, self.current?.id == id else { return }
            self.finish(throwing: MacosError.speechPlayback)
            self.synthesizer.stopSpeaking(at: .immediate)
        }
        synthesizer.speak(utterance)
    }

    func cancel(id: UUID) {
        guard current?.id == id else { return }
        finish(throwing: CancellationError())
        synthesizer.stopSpeaking(at: .immediate)
    }

    nonisolated func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didStart utterance: AVSpeechUtterance) {
        let id = ObjectIdentifier(utterance)
        Task { @MainActor in
            guard let current, ObjectIdentifier(current.utterance) == id else { return }
            startupTimeout?.cancel()
            startupTimeout = nil
            current.continuation.yield(true)
        }
    }

    nonisolated func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        finishUtterance(ObjectIdentifier(utterance), failed: false)
    }

    nonisolated func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didCancel utterance: AVSpeechUtterance) {
        finishUtterance(ObjectIdentifier(utterance), failed: true)
    }

    nonisolated private func finishUtterance(_ id: ObjectIdentifier, failed: Bool) {
        Task { @MainActor in
            guard let current, ObjectIdentifier(current.utterance) == id else { return }
            finish(throwing: failed || startupTimeout != nil ? MacosError.speechPlayback : nil)
        }
    }

    private func finish(throwing error: Error?) {
        let playback = current
        current = nil
        startupTimeout?.cancel()
        startupTimeout = nil
        playback?.continuation.finish(throwing: error)
    }
}
