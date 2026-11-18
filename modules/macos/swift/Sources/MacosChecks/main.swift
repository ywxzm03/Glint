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
