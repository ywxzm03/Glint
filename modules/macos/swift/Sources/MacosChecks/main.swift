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
