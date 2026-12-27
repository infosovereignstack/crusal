import AppKit
import WebKit
import CoreImage

@main
final class Crusal: NSObject, NSApplicationDelegate, WKScriptMessageHandler, WKNavigationDelegate {
  let app = NSApplication.shared
  let process = Process(), input = Pipe(), output = Pipe()
  var view: WKWebView!
  var window: NSWindow!
  var pending = Data()
  var allowed = Set<Int>()
  var online = Set<String>()
  var updating = false
  var entry: URL!

  static func main() {
    let delegate = Crusal()
    delegate.app.delegate = delegate
    delegate.app.setActivationPolicy(.regular)
    withExtendedLifetime(delegate) { delegate.app.run() }
  }

  func applicationDidFinishLaunching(_ notification: Notification) {
    let menu = NSMenu()
    func submenu(_ name: String, _ items: [(String, String, String)]) {
      let sub = NSMenu(title: name)
      menu.addItem(withTitle: name, action: nil, keyEquivalent: "").submenu = sub
      for (title, action, key) in items {
        sub.addItem(withTitle: title, action: Selector(action), keyEquivalent: key)
      }
    }
    submenu(
      "Crusal",
      [
        ("Check for Updates…", "checkForUpdates:", ""),
        ("Show Crusal", "reopen:", "1"), ("Hide Crusal", "hide:", "h"),
        ("Quit Crusal", "terminate:", "q"),
      ])
    submenu(
      "Edit",
      [
        ("Undo", "undo:", "z"), ("Cut", "cut:", "x"), ("Copy", "copy:", "c"),
        ("Paste", "paste:", "v"), ("Select All", "selectAll:", "a"),
      ])
    submenu("Window", [("Minimize", "performMiniaturize:", "m"), ("Hide Window", "hide:", "w")])
    app.mainMenu = menu
    let cfg = WKWebViewConfiguration()
    for channel in ["crusal", "windowAction"] { cfg.userContentController.add(self, name: channel) }
    cfg.websiteDataStore = .nonPersistent()
    view = WKWebView(frame: .zero, configuration: cfg)
    view.navigationDelegate = self
    let screen = NSScreen.main?.visibleFrame.size ?? CGSize(width: 1440, height: 900)
    let size = CGSize(width: min(screen.width - 36, 1376), height: min(screen.height - 36, 880))
    window = NSWindow(
      contentRect: NSRect(origin: .zero, size: size),
      styleMask: [.titled, .fullSizeContentView, .closable, .miniaturizable, .resizable],
      backing: .buffered, defer: false)
    window.title = "Crusal"
    window.minSize = NSSize(width: 985, height: 625)
    window.titleVisibility = .hidden
    window.titlebarAppearsTransparent = true
    window.titlebarSeparatorStyle = .none
    for b: NSWindow.ButtonType in [.closeButton, .miniaturizeButton, .zoomButton] {
      window.standardWindowButton(b)?.isHidden = true
    }
    window.isReleasedWhenClosed = false
    // Let AppKit composite the live desktop (including windows behind us).
    window.isOpaque = false
    window.backgroundColor = .clear
    let glass = NSVisualEffectView(frame: NSRect(origin: .zero, size: size))
    glass.material = .sidebar
    glass.blendingMode = .behindWindow
    glass.state = .active
    glass.appearance = NSAppearance(named: .aqua)
    window.contentView = glass
    view.setValue(false, forKey: "drawsBackground")
    view.underPageBackgroundColor = .clear
    view.frame = glass.bounds
    view.autoresizingMask = [.width, .height]
    glass.addSubview(view)
    window.center()
    let base = Bundle.main.resourceURL!.appendingPathComponent("ui")
    entry = base.appendingPathComponent("index.html")
    process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
      .appendingPathComponent("crusal-agent")
    process.standardInput = input
    process.standardOutput = output
    output.fileHandleForReading.readabilityHandler = { [weak self] h in
      let data = h.availableData
      if data.isEmpty {
        h.readabilityHandler = nil
        return
      }
      DispatchQueue.main.async { self?.consume(data) }
    }
    process.terminationHandler = { _ in
      DispatchQueue.main.async {
        let alert = NSAlert()
        alert.messageText = "The local routing service stopped"
        alert.informativeText =
          "Remote access is paused. Check that Crusal can read its settings and reopen the app."
        alert.runModal()
        NSApp.terminate(nil)
      }
    }
    do { try process.run() } catch {
      app.presentError(error)
      app.terminate(nil)
      return
    }
    view.loadFileURL(entry, allowingReadAccessTo: base)
    #if QA
      runPreview()
    #else
      scheduleUpdates()
      reopen(nil)
    #endif
  }

  func consume(_ bytes: Data) {
    pending.append(bytes)
    while let p = pending.firstIndex(of: 10) {
      let line = Data(pending[..<p])
      pending.removeSubrange(...p)
      guard var value = try? JSONSerialization.jsonObject(with: line) as? [String: Any] else {
        continue
      }
      let os = ProcessInfo.processInfo.operatingSystemVersion
      value["OSVersion"] = "\(os.majorVersion).\(os.minorVersion).\(os.patchVersion)"
      if let probe = value["Probe"] as? [String: Any], let url = probe["URL"] as? String,
        !url.isEmpty, let qr = CIFilter(name: "CIQRCodeGenerator") {
        qr.setValue(Data(url.utf8), forKey: "inputMessage")
        if let image = qr.outputImage?.transformed(by: CGAffineTransform(scaleX: 6, y: 6)),
          let bytes = CIContext().pngRepresentation(of: image, format: .RGBA8,
            colorSpace: CGColorSpaceCreateDeviceRGB()) {
          value["QR"] = "data:image/png;base64," + bytes.base64EncodedString()
        }
      }
      if value["Action"] as? String == "inspected" {
        view.callAsyncJavaScript("window.receive(result)", arguments: ["result": value], in: nil, in: .page, completionHandler: nil)
        continue
      }
      allowed = Set(
        (value["Ships"] as? [[String: Any]] ?? []).compactMap { $0["Port"] as? Int }.filter {
          $0 > 0
        })
      online = Set((value["Enabled"] as? [String: String] ?? [:]).keys)
      view.callAsyncJavaScript(
        "window.receive(result)", arguments: ["result": value], in: nil, in: .page,
        completionHandler: nil)
    }
  }

  func webView(
    _ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
    decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
  ) {
    decisionHandler(
      action.request.url?.path == entry.path && action.targetFrame?.isMainFrame == true
        ? .allow : .cancel)
  }

  func userContentController(
    _ controller: WKUserContentController, didReceive message: WKScriptMessage
  ) {
    guard message.frameInfo.isMainFrame, message.frameInfo.request.url?.path == entry.path,
      let msg = message.body as? [String: Any]
    else { return }
    if message.name == "crusal", process.isRunning {
      var request = msg
      request.removeValue(forKey: "Secret")
      // Folder paths must come from an explicit native selection.
      request = request.filter { $0.key.lowercased() != "folder" }
      if msg["Action"] as? String == "choosePier" {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = false
        panel.prompt = "Choose pier"
        panel.message = "Choose the running ship’s pier folder. Crusal checks it for this session."
        if panel.runModal() == .OK, let folder = panel.url {
          request = ["Action": "choosePier", "Folder": folder.path]
        } else {
          request = ["Action": "status"]
        }
      }
      if msg["Action"] as? String == "connectDNS", let zone = msg["Domain"] as? String {
        let alert = NSAlert()
        alert.messageText = "Connect Namecheap for " + zone
        alert.informativeText = "Enter the domain’s Dynamic DNS password from Advanced DNS. Never enter your Namecheap account password. Crusal saves it in Keychain and updates home." + zone + " while a matching Direct route is enabled."
        let field = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 300, height: 26))
        field.placeholderString = "Dynamic DNS password"
        alert.accessoryView = field
        alert.addButton(withTitle: "Connect")
        alert.addButton(withTitle: "Cancel")
        alert.window.initialFirstResponder = field
        if alert.runModal() == .alertFirstButtonReturn {
          request["Secret"] = field.stringValue
          field.stringValue = ""
        } else {
          request = ["Action": "cancelDNS"]
        }
      }
      if var line = try? JSONSerialization.data(withJSONObject: request) {
        line.append(10)
        try? input.fileHandleForWriting.write(contentsOf: line)
      }
      return
    }
    guard let act = msg["action"] as? String, let arg = msg["value"] as? String else { return }
    switch act {
    case "minimize": window.miniaturize(nil)
    case "zoom": window.zoom(nil)
    case "hide": app.hide(nil)
    case "drag":
      if let event = app.currentEvent, event.type == .leftMouseDown {
        window.performDrag(with: event)
      }
    case "copy":
      NSPasteboard.general.clearContents()
      NSPasteboard.general.setString(arg, forType: .string)
    case "updates": checkForUpdates(nil)
    case "feedback":
      NSWorkspace.shared.open(URL(string: "https://github.com/infosovereignstack/crusal/issues/new?template=beta.yml")!)
    case "terms": NSWorkspace.shared.open(URL(string: "https://letsencrypt.org/repository/")!)
    case "open":
      if let p = Int(arg), allowed.contains(p) {
        NSWorkspace.shared.open(URL(string: "http://127.0.0.1:\(p)/")!)
      }
    case "visit":
      if online.contains(arg), let url = URL(string: "https://\(arg)/") {
        NSWorkspace.shared.open(url)
      }
    default: break
    }
  }

  @objc func reopen(_ sender: Any?) {
    window.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
  }
  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool
  {
    reopen(nil)
    return true
  }
  func applicationWillTerminate(_ notification: Notification) {
    process.terminationHandler = nil
    try? input.fileHandleForWriting.close()
    if process.isRunning { process.waitUntilExit() }
  }
}
