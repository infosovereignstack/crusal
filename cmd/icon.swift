import AppKit

let icon = NSImage(contentsOfFile: "ui/crusal.svg")!
let path = URL(fileURLWithPath: "build/Crusal.iconset")
try FileManager.default.createDirectory(at: path, withIntermediateDirectories: true)
for base in [16, 32, 128, 256, 512] {
  for scale in 1...2 {
    let n = base * scale
    let bitmap = NSBitmapImageRep(
      bitmapDataPlanes: nil, pixelsWide: n, pixelsHigh: n, bitsPerSample: 8, samplesPerPixel: 4,
      hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    let pad = CGFloat(n) * 0.085
    let rect = NSRect(x: pad, y: pad, width: CGFloat(n) - 2 * pad, height: CGFloat(n) - 2 * pad)
    NSBezierPath(roundedRect: rect, xRadius: pad * 2, yRadius: pad * 2).addClip()
    icon.draw(in: rect)
    NSGraphicsContext.restoreGraphicsState()
    let suffix = scale == 1 ? "" : "@2x"
    try bitmap.representation(using: .png, properties: [:])!.write(
      to: path.appendingPathComponent("icon_\(base)x\(base)\(suffix).png"))
  }
}

func record(_ code: String, _ data: Data) -> Data {
  var size = UInt32(data.count + 8).bigEndian
  return Data(code.utf8) + withUnsafeBytes(of: &size) { Data($0) } + data
}
var body = Data()
for (base, normal, retina) in [
  (16, "icp4", "ic11"), (32, "icp5", "ic12"), (128, "ic07", "ic13"), (256, "ic08", "ic14"),
  (512, "ic09", "ic10"),
] {
  for (scale, name) in [("", normal), ("@2x", retina)] {
    let data = try Data(contentsOf: path.appendingPathComponent("icon_\(base)x\(base)\(scale).png"))
    body.append(record(name, data))
  }
}
try record("icns", body).write(
  to: URL(fileURLWithPath: "build/Crusal.app/Contents/Resources/Crusal.icns"))
