import Foundation
import CoreGraphics
import ImageIO
import Vision

let cursorLogPath = ProcessInfo.processInfo.environment["CURSOR_LOG"]

func logCursor(_ pt: CGPoint, _ kind: String) {
    guard let path = cursorLogPath else { return }
    let ms = Int64(Date().timeIntervalSince1970 * 1000.0)
    let line = "\(ms)\t\(pt.x)\t\(pt.y)\t\(kind)\n"
    if let data = line.data(using: .utf8) {
        if FileManager.default.fileExists(atPath: path) {
            if let fh = try? FileHandle(forWritingTo: URL(fileURLWithPath: path)) {
                fh.seekToEndOfFile()
                fh.write(data)
                try? fh.close()
            }
        } else {
            try? data.write(to: URL(fileURLWithPath: path))
        }
    }
}

func currentMouse() -> CGPoint {
    return CGEvent(source: nil)?.location ?? CGPoint(x: 500, y: 500)
}

func moveSmooth(to end: CGPoint, duration: Double) {
    let start = currentMouse()
    let fps = 60.0
    let steps = max(1, Int(duration * fps))
    let dt = UInt32(1_000_000.0 / fps)
    logCursor(start, "move")
    for i in 1...steps {
        let t = Double(i) / Double(steps)
        let ease = t < 0.5 ? 4 * t * t * t : 1 - pow(-2 * t + 2, 3) / 2
        let x = start.x + (end.x - start.x) * ease
        let y = start.y + (end.y - start.y) * ease
        let pt = CGPoint(x: x, y: y)
        if let ev = CGEvent(mouseEventSource: nil, mouseType: .mouseMoved, mouseCursorPosition: pt, mouseButton: .left) {
            ev.post(tap: .cghidEventTap)
        }
        logCursor(pt, "move")
        usleep(dt)
    }
}

func click(at pt: CGPoint) {
    if let down = CGEvent(mouseEventSource: nil, mouseType: .leftMouseDown, mouseCursorPosition: pt, mouseButton: .left),
       let up = CGEvent(mouseEventSource: nil, mouseType: .leftMouseUp, mouseCursorPosition: pt, mouseButton: .left) {
        down.post(tap: .cghidEventTap)
        logCursor(pt, "click")
        usleep(45_000)
        up.post(tap: .cghidEventTap)
        logCursor(pt, "mouseup")
    }
}

func keyPress(_ keyCode: CGKeyCode, flags: CGEventFlags = []) {
    if let down = CGEvent(keyboardEventSource: nil, virtualKey: keyCode, keyDown: true),
       let up = CGEvent(keyboardEventSource: nil, virtualKey: keyCode, keyDown: false) {
        down.flags = flags
        up.flags = flags
        down.post(tap: .cghidEventTap)
        usleep(25_000)
        up.post(tap: .cghidEventTap)
    }
}

func typeText(_ text: String, charDelayMs: Int = 32) {
    for scalar in text.unicodeScalars {
        if scalar == "\n" {
            keyPress(36)
            usleep(UInt32(charDelayMs * 1000))
            continue
        }
        var utf16 = Array(String(scalar).utf16)
        if let down = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: true),
           let up = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: false) {
            down.keyboardSetUnicodeString(stringLength: utf16.count, unicodeString: &utf16)
            up.keyboardSetUnicodeString(stringLength: utf16.count, unicodeString: &utf16)
            down.post(tap: .cghidEventTap)
            usleep(12_000)
            up.post(tap: .cghidEventTap)
        }
        usleep(UInt32(charDelayMs * 1000))
    }
}

struct TextMatch {
    let text: String
    let center: CGPoint
    let height: Double
    let isCard: Bool
}

// Sample background pixel slightly above the text center to distinguish node cards (green/brown) from beige canvas
func isNodeCardBackground(_ img: CGImage, normX: Double, normYBottomUp: Double) -> Bool {
    let pw = img.width
    let ph = img.height
    let px = max(0, min(pw - 1, Int(normX * Double(pw))))
    // 14px above text center (inside the card padding, above letters)
    let py = max(0, min(ph - 1, Int((1.0 - normYBottomUp) * Double(ph)) - 14))
    guard let dp = img.dataProvider, let data = dp.data else { return false }
    let ptr = CFDataGetBytePtr(data)!
    let bpp = img.bitsPerPixel / 8
    let bpr = img.bytesPerRow
    let off = py * bpr + px * bpp
    let r = Int(ptr[off])
    let g = Int(ptr[off + 1])
    let b = Int(ptr[off + 2])
    // Beige canvas is ~ (244, 240, 230): r > g + 2 and r > 220.
    // Green card is ~ (229, 238, 233): g >= r. Brown active card: r < 190.
    return (g >= r - 1) || (r < 190)
}

func findText(_ query: String, region: CGRect?, preferCard: Bool) -> TextMatch? {
    let snapPath = "/tmp/numen-demo/vision_snap.png"
    let proc = Process()
    proc.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
    proc.arguments = ["-x", snapPath]
    try? proc.run()
    proc.waitUntilExit()

    guard let src = CGImageSourceCreateWithURL(URL(fileURLWithPath: snapPath) as CFURL, nil),
          let cgImg = CGImageSourceCreateImageAtIndex(src, 0, nil) else {
        return nil
    }

    let screenBounds = CGDisplayBounds(CGMainDisplayID())
    let sw = Double(screenBounds.width)
    let sh = Double(screenBounds.height)

    var matches: [TextMatch] = []
    let req = VNRecognizeTextRequest { request, _ in
        guard let obs = request.results as? [VNRecognizedTextObservation] else { return }
        let q = query.lowercased()
        for o in obs {
            guard let top = o.topCandidates(1).first else { continue }
            let str = top.string
            if str.lowercased().contains(q) {
                let box = o.boundingBox
                let cx = Double(box.midX) * sw
                let cy = (1.0 - Double(box.midY)) * sh
                let h = Double(box.height) * sh
                let pt = CGPoint(x: cx, y: cy)
                if let r = region, !r.contains(pt) { continue }
                let card = isNodeCardBackground(cgImg, normX: Double(box.midX), normYBottomUp: Double(box.midY))
                matches.append(TextMatch(text: str, center: pt, height: h, isCard: card))
            }
        }
    }
    req.recognitionLevel = .accurate
    req.usesLanguageCorrection = false

    let handler = VNImageRequestHandler(cgImage: cgImg, options: [:])
    try? handler.perform([req])

    if preferCard {
        let cards = matches.filter { $0.isCard }
        if let best = cards.max(by: { $0.height < $1.height }) {
            return best
        }
    }
    return matches.max(by: { $0.height < $1.height })
}

func parseRegion(_ s: String?) -> CGRect? {
    guard let s = s else { return nil }
    let parts = s.split(separator: ",").compactMap { Double($0) }
    guard parts.count == 4 else { return nil }
    return CGRect(x: parts[0], y: parts[1], width: parts[2] - parts[0], height: parts[3] - parts[1])
}

let args = CommandLine.arguments
if args.count < 2 { exit(1) }
switch args[1] {
case "move":
    let x = Double(args[2])!, y = Double(args[3])!, dur = args.count > 4 ? Double(args[4]) ?? 0.45 : 0.45
    moveSmooth(to: CGPoint(x: x, y: y), duration: dur)
case "click":
    let x = Double(args[2])!, y = Double(args[3])!
    click(at: CGPoint(x: x, y: y))
case "dblclick":
    let x = Double(args[2])!, y = Double(args[3])!
    let pt = CGPoint(x: x, y: y)
    for n in 1...2 {
        if let d = CGEvent(mouseEventSource: nil, mouseType: .leftMouseDown, mouseCursorPosition: pt, mouseButton: .left),
           let u = CGEvent(mouseEventSource: nil, mouseType: .leftMouseUp, mouseCursorPosition: pt, mouseButton: .left) {
            d.setIntegerValueField(.mouseEventClickState, value: Int64(n))
            u.setIntegerValueField(.mouseEventClickState, value: Int64(n))
            d.post(tap: .cghidEventTap); usleep(30_000); u.post(tap: .cghidEventTap)
        }
        usleep(40_000)
    }
case "rclick":
    let x = Double(args[2])!, y = Double(args[3])!
    let pt = CGPoint(x: x, y: y)
    if let d = CGEvent(mouseEventSource: nil, mouseType: .rightMouseDown, mouseCursorPosition: pt, mouseButton: .right),
       let u = CGEvent(mouseEventSource: nil, mouseType: .rightMouseUp, mouseCursorPosition: pt, mouseButton: .right) {
        d.post(tap: .cghidEventTap); usleep(40_000); u.post(tap: .cghidEventTap)
    }
case "type":
    let text = args[2]
    let delay = args.count > 3 ? Int(args[3]) ?? 32 : 32
    typeText(text, charDelayMs: delay)
case "find-text":
    let q = args[2]
    let reg = args.count > 3 ? parseRegion(args[3]) : nil
    if let m = findText(q, region: reg, preferCard: true) {
        print("FOUND \"\(m.text)\" at (\(Int(m.center.x)),\(Int(m.center.y))) h=\(String(format: "%.1f", m.height)) card=\(m.isCard)")
    } else {
        print("NOT_FOUND \(q)")
        exit(2)
    }
case "click-text":
    let q = args[2]
    let dur = args.count > 3 ? Double(args[3]) ?? 0.45 : 0.45
    let reg = args.count > 4 ? parseRegion(args[4]) : nil
    let preferCard = args.count > 5 ? (args[5] == "card") : false
    if let m = findText(q, region: reg, preferCard: preferCard) {
        print("CLICK \"\(m.text)\" at (\(Int(m.center.x)),\(Int(m.center.y))) h=\(String(format: "%.1f", m.height)) card=\(m.isCard)")
        moveSmooth(to: m.center, duration: dur)
        // Hold cleanly on target for 220ms BEFORE clicking so cursor visually arrives first!
        usleep(220_000)
        click(at: m.center)
    } else {
        print("NOT_FOUND \(q)")
        exit(2)
    }
default:
    exit(1)
}
