import AppKit
import WebKit

extension Crusal {
  func runPreview() {
    window.setContentSize(NSSize(width: 1376, height: 880))
    window.orderBack(nil)
    DispatchQueue.main.asyncAfter(deadline: .now() + 4) { [self] in
      view.evaluateJavaScript("document.querySelectorAll('.ship').length") { count, error in
        print("Loaded ships", count ?? "nil", error ?? "")
      }
      snapshot("preview") {
        self.view.evaluateJavaScript("document.querySelector('nav [data-action=connection]').click()") { _, _ in
          DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) {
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
