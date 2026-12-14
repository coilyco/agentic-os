// The Secure Enclave for src/chip.rs. CryptoKit hands a key out as a blob only this Mac's
// chip can open, so it needs no keychain item and no entitlement.
import CryptoKit
import Foundation
import LocalAuthentication
import Security

private let cancelled = -1
private let lockout = -2
private let failed = -4

private func emit(_ data: Data, _ out: UnsafeMutablePointer<UInt8>, _ capacity: Int) -> Int {
  guard data.count <= capacity else { return failed }
  data.copyBytes(to: out, count: data.count)
  return data.count
}

// The caller's buffer is zeroed and longer than this, so the text ends at a nul.
private func explain(_ error: Error, _ out: UnsafeMutablePointer<UInt8>, _ capacity: Int) -> Int {
  let detail = error as NSError
  switch (detail.domain, detail.code) {
  case (LAErrorDomain, -2), (LAErrorDomain, -4), (LAErrorDomain, -9), ("CryptoTokenKit", -4), (NSOSStatusErrorDomain, -128):
    return cancelled
  case (LAErrorDomain, -8):
    return lockout
  default:
    _ = emit(Data("\(detail.domain) \(detail.code)".utf8.prefix(capacity - 1)), out, capacity)
    return failed
  }
}

// For reads that must never put up a dialog.
private func silent() -> LAContext {
  let context = LAContext()
  context.interactionNotAllowed = true
  return context
}

@_cdecl("treehouse_enclave_readiness")
public func treehouseEnclaveReadiness() -> Int32 {
  guard SecureEnclave.isAvailable else { return 2 }
  var error: NSError?
  if LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: &error) { return 0 }
  return error?.code == LAError.Code.passcodeNotSet.rawValue ? 1 : 2
}

@_cdecl("treehouse_enclave_create")
public func treehouseEnclaveCreate(_ presence: Bool, _ out: UnsafeMutablePointer<UInt8>, _ capacity: Int) -> Int {
  let flags: SecAccessControlCreateFlags = presence ? [.privateKeyUsage, .userPresence] : [.privateKeyUsage]
  var refused: Unmanaged<CFError>?
  guard let access = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, flags, &refused) else {
    return refused.map { explain($0.takeRetainedValue(), out, capacity) } ?? failed
  }
  do {
    let key = try SecureEnclave.P256.Signing.PrivateKey(accessControl: access)
    return emit(key.dataRepresentation, out, capacity)
  } catch {
    return explain(error, out, capacity)
  }
}

@_cdecl("treehouse_enclave_public")
public func treehouseEnclavePublic(_ blob: UnsafePointer<UInt8>, _ length: Int, _ out: UnsafeMutablePointer<UInt8>, _ capacity: Int) -> Int {
  do {
    let data = Data(bytes: blob, count: length)
    let key = try SecureEnclave.P256.Signing.PrivateKey(dataRepresentation: data, authenticationContext: silent())
    return emit(key.publicKey.x963Representation, out, capacity)
  } catch {
    return explain(error, out, capacity)
  }
}

@_cdecl("treehouse_enclave_sign")
public func treehouseEnclaveSign(
  _ blob: UnsafePointer<UInt8>, _ length: Int, _ message: UnsafePointer<UInt8>, _ messageLength: Int,
  _ reason: UnsafePointer<CChar>, _ out: UnsafeMutablePointer<UInt8>, _ capacity: Int
) -> Int {
  let context = LAContext()
  context.localizedReason = String(cString: reason)
  do {
    let data = Data(bytes: blob, count: length)
    let key = try SecureEnclave.P256.Signing.PrivateKey(dataRepresentation: data, authenticationContext: context)
    let signature = try key.signature(for: Data(bytes: message, count: messageLength))
    return emit(signature.derRepresentation, out, capacity)
  } catch {
    return explain(error, out, capacity)
  }
}
