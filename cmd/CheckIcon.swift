import AppKit

// Loading the ICNS with NSImage alone missed the Finder corruption in 0.4.0.
// Ask the workspace to render the packaged app at common Finder sizes.
let url = URL(fileURLWithPath: CommandLine.arguments[1]).standardizedFileURL
let icon = NSWorkspace.shared.icon(forFile: url.path)
var failed = false
for n in [16, 32, 64, 128] {
  let bitmap = NSBitmapImageRep(
    bitmapDataPlanes: nil, pixelsWide: n, pixelsHigh: n, bitsPerSample: 8,
    samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
    colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
  NSGraphicsContext.saveGraphicsState()
  NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
  icon.draw(in: NSRect(x: 0, y: 0, width: n, height: n))
  NSGraphicsContext.restoreGraphicsState()

  var colored = 0, dark = 0, light = 0
  for y in 0..<n {
    for x in 0..<n {
      guard let color = bitmap.colorAt(x: x, y: y), color.alphaComponent > 0.8 else { continue }
      let rgb = [color.redComponent, color.greenComponent, color.blueComponent]
      if rgb.max()! - rgb.min()! > 0.20 { colored += 1 }
      if rgb.max()! < 0.36 { dark += 1 }
      if rgb.min()! > 0.70 { light += 1 }
    }
  }
  // Allow for subtle system tinting, shadows and antialiased edges.
  if colored > n*n/20 || dark < n*n/12 || light < n*n/40 {
    print("Unexpected Finder icon at \(n)px (colored \(colored), dark \(dark), light \(light))")
    failed = true
  }
}
if failed { exit(1) }
print("Verified Crusal Finder icons at 16, 32, 64 and 128 px")
