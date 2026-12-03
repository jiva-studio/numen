import Cocoa
import CoreGraphics

let args = CommandLine.arguments
guard args.count >= 3 else { exit(1) }
let outPath = args[1]
let headline = args[2]
let subtitle = args.count >= 4 ? args[3] : ""

let width = 2560
let height = 1440
let rep = NSBitmapImageRep(
    bitmapDataPlanes: nil, pixelsWide: width, pixelsHigh: height,
    bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
    colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
)!
NSGraphicsContext.saveGraphicsState()
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)

// Numen warm paper background (#F4F1E8)
let bg = NSColor(srgbRed: 244/255.0, green: 241/255.0, blue: 232/255.0, alpha: 1.0)
bg.setFill()
NSRect(x: 0, y: 0, width: width, height: height).fill()

// Subtle warm terracotta accent pill above headline (#9A5220)
let accent = NSColor(srgbRed: 154/255.0, green: 82/255.0, blue: 32/255.0, alpha: 1.0)
accent.setFill()
let pillW: CGFloat = 96
let pillH: CGFloat = 10
let pillY: CGFloat = subtitle.isEmpty ? 810 : 855
NSBezierPath(roundedRect: NSRect(x: (CGFloat(width) - pillW)/2, y: pillY, width: pillW, height: pillH), xRadius: 5, yRadius: 5).fill()

// Headline (#2B2622)
let ink = NSColor(srgbRed: 43/255.0, green: 38/255.0, blue: 34/255.0, alpha: 1.0)
let pStyle = NSMutableParagraphStyle()
pStyle.alignment = .center
let headFont = NSFont.systemFont(ofSize: 124, weight: .semibold)
let headAttrs: [NSAttributedString.Key: Any] = [
    .font: headFont,
    .foregroundColor: ink,
    .paragraphStyle: pStyle,
    .kern: -2.0
]
let headY: CGFloat = subtitle.isEmpty ? 620 : 665
(headline as NSString).draw(in: NSRect(x: 160, y: headY, width: CGFloat(width - 320), height: 170), withAttributes: headAttrs)

if !subtitle.isEmpty {
    let muted = NSColor(srgbRed: 118/255.0, green: 108/255.0, blue: 97/255.0, alpha: 1.0)
    let subFont = NSFont.systemFont(ofSize: 48, weight: .regular)
    let subAttrs: [NSAttributedString.Key: Any] = [
        .font: subFont,
        .foregroundColor: muted,
        .paragraphStyle: pStyle
    ]
    (subtitle as NSString).draw(in: NSRect(x: 200, y: 560, width: CGFloat(width - 400), height: 90), withAttributes: subAttrs)
}

NSGraphicsContext.restoreGraphicsState()
let png = rep.representation(using: .png, properties: [:])!
try! png.write(to: URL(fileURLWithPath: outPath))
