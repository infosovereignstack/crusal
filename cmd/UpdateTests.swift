import Foundation
import CryptoKit

@main struct UpdateTests {
  static func main() throws {
    let data = Data("temporary release".utf8)
    let file = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try data.write(to: file)
    defer { try? FileManager.default.removeItem(at: file) }
    let hash = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
    let item=Release.Asset(name:"Crusal-0.10.0-arm64.dmg",digest:"sha256:"+hash,size:data.count)
    let release=Release(tag_name:"v0.10.0",draft:false,prerelease:false,assets:[item])
    precondition(release.newer(than:"0.9.9") && !release.newer(than:"0.10.0") && !release.newer(than:"1.0.0"))
    for tag in ["v1.2.3-beta.1","v1.2","v2.0.0/Other","1.2.3"] {
      precondition(!Release(tag_name:tag,draft:false,prerelease:false,assets:[]).newer(than:"0.4.0"))
    }
    try release.verify(file)
    try Data(repeating:0,count:data.count).write(to:file)
    do { try release.verify(file); fatalError("corrupt release accepted") } catch UpdateError.invalid {}
    if CommandLine.arguments.count == 3 {
      let src=URL(fileURLWithPath:CommandLine.arguments[1])
      let dest=URL(fileURLWithPath:CommandLine.arguments[2])
      let plist = try Data(contentsOf: URL(fileURLWithPath: "cmd/Info.plist"))
      let info = try PropertyListSerialization.propertyList(from: plist, format: nil) as! [String: Any]
      let version = info["CFBundleShortVersionString"] as! String
      let staged=try stageUpdate(src,version:version,destination:dest)
      precondition(renamex_np(staged.path,dest.path,UInt32(RENAME_SWAP)) == 0)
      try validateBundle(dest,version:version)
      try FileManager.default.removeItem(at:staged)
      print("Verified staging and atomic swap")
    }
    print("Update tests passed")
  }
}
