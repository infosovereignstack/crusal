import AppKit
import WebKit

extension Crusal {
  func runPreview() {
    window.setContentSize(NSSize(width: 1376, height: 880))
    window.orderBack(nil)
    DispatchQueue.main.asyncAfter(deadline: .now() + 4) { [self] in
      guard !window.isOpaque, window.backgroundColor == .clear,
        let glass = window.contentView as? NSVisualEffectView,
        glass.blendingMode == .behindWindow, view.superview === glass,
        view.value(forKey: "drawsBackground") as? Bool == false,
        view.bounds.size == glass.bounds.size
      else { fatalError("Native transparency or sizing failed") }
      view.evaluateJavaScript("document.querySelectorAll('.ship').length") { count, error in
        print("Loaded ships", count ?? "nil", error ?? "")
      }
      snapshot("preview") { self.previewTab("dns", then: "checks") }
    }
  }

  func previewTab(_ name: String, then next: String? = nil) {
    view.evaluateJavaScript("""
      document.querySelector('nav [data-action=\(name)]').click();
      !document.querySelector('dialog').open && !document.querySelector('#workspace').hidden &&
      getComputedStyle(document.body).backgroundImage === 'none' &&
      document.querySelector('#workspace h1').textContent
      """) { title, _ in
      guard title as? String == (name == "dns" ? "Domain setup" : "Test connection")
        else { fatalError("Could not load \(name) inline") }
      print("Verified inline tab", title!)
      self.snapshot("preview-" + name) {
        if let next { self.previewTab(next) }
        else {
          self.view.evaluateJavaScript("document.querySelector('nav [data-action=connection]').click(); !document.querySelector('dialog').open && !!document.querySelector('#mapping')") { ok, _ in
            guard ok as? Bool == true else { fatalError("Connection did not open inline") }
            self.snapshot("direct") { NSApp.terminate(nil) }
          }
        }
      }
    }
  }

  func snapshot(_ name: String, done: @escaping () -> Void) {
    let config = WKSnapshotConfiguration()
    config.snapshotWidth = NSNumber(value: 1376 / (window.screen?.backingScaleFactor ?? 1))
    view.takeSnapshot(with:config) { image,error in
      if let raw=image?.tiffRepresentation, let png=NSBitmapImageRep(data:raw)?.representation(using:.png,properties:[:]) {
        try? png.write(to:URL(fileURLWithPath:"build/" + name + ".png"))
      } else { print(error ?? "Snapshot failed") }
      done()
    }
  }
}
