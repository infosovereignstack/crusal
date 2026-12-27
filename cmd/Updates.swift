import AppKit
import CryptoKit

// The web view can request a check. It cannot choose a URL, a digest or an app path.
struct Release: Decodable {
  struct Asset: Decodable {
    let name: String
    let digest: String?
    let size: Int
  }
  let tag_name: String
  let draft, prerelease: Bool
  let assets: [Asset]
  var version: String { String(tag_name.dropFirst()) }
  var filename: String { "Crusal-\(version)-arm64.dmg" }
  var download: URL {
    URL(string: "https://github.com/infosovereignstack/crusal/releases/download/\(tag_name)/\(filename)")!
  }

  func newer(than installed: String) -> Bool {
    guard !draft, !prerelease, tag_name.range(of: #"^v[0-9]{1,8}\.[0-9]{1,8}\.[0-9]{1,8}$"#, options: .regularExpression) != nil else { return false }
    let parts = version.split(separator: ".").compactMap { Int($0) }
    let local = installed.split(separator: ".").compactMap { Int($0) }
    return parts.count == 3 && local.count == 3 && local.lexicographicallyPrecedes(parts)
  }

  func verify(_ file: URL) throws {
    guard let item = assets.first(where: { $0.name == filename }),
      (1...100_000_000).contains(item.size),
      try file.resourceValues(forKeys: [.fileSizeKey]).fileSize == item.size
    else { throw UpdateError.invalid }
    let data = try Data(contentsOf: file, options: .mappedIfSafe)
    let hash = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
    guard item.digest == "sha256:" + hash else { throw UpdateError.invalid }
  }
}

enum UpdateError: Error { case invalid, unavailable }

func runTool(_ executable: String, _ arguments: [String]) throws {
  let tool = Process()
  tool.executableURL = URL(fileURLWithPath: executable)
  tool.arguments = arguments
  tool.standardOutput = FileHandle.nullDevice
  try tool.run()
  tool.waitUntilExit()
  guard tool.terminationStatus == 0 else { throw UpdateError.invalid }
}

func validateBundle(_ app: URL, version: String) throws {
  let info = app.appendingPathComponent("Contents/Info.plist")
  let attrs = try app.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
  guard attrs.isDirectory == true, attrs.isSymbolicLink != true,
    let plist = try PropertyListSerialization.propertyList(from: Data(contentsOf: info), format: nil) as? [String:Any],
    plist["CFBundleIdentifier"] as? String == "local.crusal.desktop",
    plist["CFBundleExecutable"] as? String == "Crusal",
    plist["CFBundleShortVersionString"] as? String == version
  else { throw UpdateError.invalid }
  try runTool("/usr/bin/codesign", ["--verify", "--strict", "--deep", app.path])
}

func stageUpdate(_ file: URL, version: String, destination: URL) throws -> URL {
  let fm = FileManager.default
  let dir = try fm.url(for: .itemReplacementDirectory, in: .userDomainMask, appropriateFor: destination, create: true)
  let mount = dir.appendingPathComponent("image")
  let staged = dir.appendingPathComponent("Crusal.app")
  try fm.createDirectory(at: mount, withIntermediateDirectories: false)
  try runTool("/usr/bin/hdiutil", ["attach", "-readonly", "-nobrowse", "-noautoopen", "-mountpoint", mount.path, file.path])
  defer { try? runTool("/usr/bin/hdiutil", ["detach", mount.path]) }
  let src = mount.appendingPathComponent("Crusal.app")
  try validateBundle(src, version: version)
  try fm.copyItem(at: src, to: staged)
  try validateBundle(staged, version: version)
  return staged
}

#if !UPDATE_TESTS
extension Crusal {
  func scheduleUpdates() {
    DispatchQueue.main.asyncAfter(deadline: .now()+5) { self.checkRelease(manual: false) }
    Timer.scheduledTimer(withTimeInterval: 6*3600, repeats: true) { _ in self.checkRelease(manual: false) }
  }
  @objc func checkForUpdates(_ sender: Any?) { checkRelease(manual: true) }

  func ask(_ title: String, _ details: String, action: String? = nil) -> Bool {
    let alert = NSAlert()
    alert.messageText = title
    alert.informativeText = details
    alert.addButton(withTitle: action ?? "OK")
    if action != nil { alert.addButton(withTitle: "Later") }
    return alert.runModal() == .alertFirstButtonReturn
  }

  func checkRelease(manual: Bool) {
    if updating {
      if manual { _ = ask("Update in progress", "Crusal is contacting GitHub or verifying a download.") }
      return
    }
    updating = true
    Task { @MainActor in
      defer { updating = false }
      do {
        let current = Bundle.main.infoDictionary!["CFBundleShortVersionString"] as! String
        let feed = URL(string:"https://api.github.com/repos/infosovereignstack/crusal/releases/latest")!
        var request = URLRequest(url: feed, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 20)
        request.setValue("Crusal/"+current, forHTTPHeaderField:"User-Agent")
        let (data, response) = try await URLSession.shared.data(for: request)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw UpdateError.unavailable }
        let release = try JSONDecoder().decode(Release.self, from: data)
        let newer = release.newer(than: current)
        view.callAsyncJavaScript("window.updateAvailable(version)", arguments: ["version": newer ? release.version : ""], in:nil, in:.page, completionHandler:nil)
        guard manual else { return }
        guard newer else {
          _ = ask("Crusal is up to date", "You have version "+current+".")
          return
        }
        guard release.assets.contains(where: {$0.name == release.filename && $0.digest != nil}) else { throw UpdateError.invalid }
        let dest = Bundle.main.bundleURL
        let apps = ["/Applications", NSHomeDirectory()+"/Applications"]
        let installed = apps.contains(dest.deletingLastPathComponent().path) && dest.lastPathComponent == "Crusal.app"
        let message = installed ? "Crusal will verify the download and ask before restarting. Restarting pauses all routes." : "You’re running outside Applications. Open the downloaded disk image and drag Crusal to Applications."
        guard ask("Crusal "+release.version+" is available", message, action:"Download") else { return }
        let (url, reply) = try await URLSession.shared.download(from: release.download)
        guard (reply as? HTTPURLResponse)?.statusCode == 200 else { throw UpdateError.unavailable }
        let dmg = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString+".dmg")
        try FileManager.default.moveItem(at: url, to: dmg)
        try release.verify(dmg)
        if !installed {
          NSWorkspace.shared.open(dmg)
          return
        }
        defer { try? FileManager.default.removeItem(at: dmg) }
        let staged = try await Task.detached {
          try stageUpdate(dmg, version:release.version, destination:dest)
        }.value
        guard ask("Install Crusal "+release.version+"?", "Remote access will pause. Your settings stay on this Mac. Re-enable routes after the app restarts.", action:"Install and restart") else {
          try? FileManager.default.removeItem(at: staged)
          return
        }
        // Swap on one filesystem. A failed swap leaves the original app in place.
        guard renamex_np(staged.path, dest.path, UInt32(RENAME_SWAP)) == 0 else { throw UpdateError.unavailable }
        let launcher = Process()
        launcher.executableURL = URL(fileURLWithPath:"/usr/bin/open")
        launcher.arguments = ["-n",dest.path]
        do { try launcher.run() }
        catch {
          _ = renamex_np(staged.path,dest.path,UInt32(RENAME_SWAP))
          throw error
        }
        NSApp.terminate(nil)
      } catch {
        if manual && ask("Couldn’t complete the update", "Check your network and permission to update Applications. You can also download the latest disk image from GitHub.", action:"View releases") {
          NSWorkspace.shared.open(URL(string:"https://github.com/infosovereignstack/crusal/releases")!)
        }
      }
    }
  }
}
#endif
