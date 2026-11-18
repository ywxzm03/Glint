import CoreGraphics
import Foundation
import Macos

func require(_ condition: @autoclosure () -> Bool, _ message: String) {
    if !condition() {
        FileHandle.standardError.write(Data((message + "\n").utf8))
        exit(1)
    }
}

let rect = backingPixelRect(
    local: CGRect(x: 10, y: 20, width: 100, height: 50),
    screenFrame: CGRect(x: 0, y: 0, width: 1440, height: 900),
    scale: 2
)
require(rect == CGRect(x: 20, y: 1660, width: 200, height: 100), "backing pixel conversion")

let unitRect = topLeftUnitRect(CGRect(x: 0.2, y: 0.3, width: 0.2, height: 0.1))
require(abs(unitRect.minX - 0.2) < 0.0001, "Vision x")
require(abs(unitRect.minY - 0.6) < 0.0001, "Vision y")
require(abs(unitRect.width - 0.2) < 0.0001, "Vision width")
require(abs(unitRect.height - 0.1) < 0.0001, "Vision height")

let result = makeOCRResult([
    OCRLine(text: "first", x: 0.1, y: 0.7, width: 0.3, height: 0.1, confidence: 0.9),
    OCRLine(text: "第二行", x: 0.1, y: 0.5, width: 0.4, height: 0.1, confidence: 0.8),
])
require(result.text == "first\n第二行", "OCR order and line joining")
require(result.lines.count == 2, "OCR line count")
require(result.lines[1].text == "第二行", "OCR line text")
