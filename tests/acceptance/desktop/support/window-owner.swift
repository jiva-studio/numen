import CoreGraphics
import Foundation
let owner = CommandLine.arguments[1]
let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] ?? []
let found = list.filter { ($0[kCGWindowOwnerName as String] as? String) == owner && (($0[kCGWindowBounds as String] as? [String: Any])?["Width"] as? Double ?? 0) > 200 }
print(found.count)
exit(found.isEmpty ? 1 : 0)
