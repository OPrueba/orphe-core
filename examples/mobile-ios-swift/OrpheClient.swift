import Foundation
import Network
import OrpheCore // Embed mobile/OrpheCore.xcframework in Xcode (Embed & Sign)

/// Example Swift wrapper demonstrating how an iOS app integrates mobile/OrpheCore.xcframework.
final class OrpheClient: NSObject, MobileEventHandlerProtocol {
    private var node: MobileNode?
    private let pathMonitor = NWPathMonitor()
    private let monitorQueue = DispatchQueue(label: "orphe.network.monitor")
    private var onEventCallback: ((String) -> Void)?

    /// Starts the in-process Orphe-Core node inside the app's Application Support directory.
    /// Both `relay` and `identification` multiaddresses are required.
    func start(
        relay: String,
        identification: String,
        enableMDNS: Bool = false,
        enableDHT: Bool = false,
        onEvent: @escaping (String) -> Void
    ) throws {
        guard !relay.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw NSError(domain: "OrpheClient", code: -3, userInfo: [NSLocalizedDescriptionKey: "relay multiaddress is required"])
        }
        guard !identification.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw NSError(domain: "OrpheClient", code: -4, userInfo: [NSLocalizedDescriptionKey: "identification multiaddress is required"])
        }
        let appSupport = try FileManager.default.url(
            for: .applicationSupportDirectory,
            in: .userDomainMask,
            appropriateFor: nil,
            create: true
        )
        let stateDir = appSupport.appendingPathComponent("orphe-core-state", isDirectory: true)
        try FileManager.default.createDirectory(at: stateDir, withIntermediateDirectories: true)

        self.onEventCallback = onEvent

        let configDict: [String: Any] = [
            "state_dir": stateDir.path,
            "relay": relay,
            "identification": identification,
            "mdns": enableMDNS,
            "dht": enableDHT,
        ]

        let configData = try JSONSerialization.data(withJSONObject: configDict)
        let configJSON = String(data: configData, encoding: .utf8) ?? "{}"

        var startErr: NSError?
        guard let started = MobileStartJSON(configJSON, self, &startErr) else {
            throw startErr ?? NSError(domain: "OrpheClient", code: -1)
        }
        self.node = started

        // Automatically refresh peer paths on Wi-Fi <-> Cellular transitions.
        pathMonitor.pathUpdateHandler = { [weak self] path in
            if path.status == .satisfied {
                try? self?.node?.refreshNetwork()
            }
        }
        pathMonitor.start(queue: monitorQueue)
    }

    /// MobileEventHandlerProtocol callback invoked from Go runtime goroutine.
    func onEvent(_ eventJSON: String?) {
        guard let eventJSON else { return }
        DispatchQueue.main.async { [weak self] in
            self?.onEventCallback?(eventJSON)
        }
    }

    func peerID() -> String {
        node?.peerID() ?? ""
    }

    func pairingCode() throws -> String {
        guard let node else { throw NSError(domain: "OrpheClient", code: -2) }
        return try node.pairingCode()
    }

    /// Calls any /api/v1/* endpoint in-memory (no loopback HTTP port required).
    func request(method: String, path: String, body: [String: Any]? = nil) throws -> String {
        guard let node else { throw NSError(domain: "OrpheClient", code: -2) }
        var bodyJSON = ""
        if let body {
            let data = try JSONSerialization.data(withJSONObject: body)
            bodyJSON = String(data: data, encoding: .utf8) ?? ""
        }
        return try node.request(method, path: path, bodyJSON: bodyJSON)
    }

    func pair(pairingCode: String) throws -> String {
        try request(method: "POST", path: "/api/v1/peers", body: ["pairing_code": pairingCode])
    }

    func addForward(id: String, proto: String, listen: String, peerID: String, serviceID: String) throws -> String {
        try request(method: "POST", path: "/api/v1/forwards", body: [
            "id": id,
            "protocol": proto,
            "listen": listen,
            "peer_id": peerID,
            "service_id": serviceID,
        ])
    }

    /// Call from SceneDelegate.sceneDidBecomeActive to recover connections after iOS suspend.
    func handleAppForeground() {
        try? node?.refreshNetwork()
    }

    func stop() {
        pathMonitor.cancel()
        try? node?.stop()
        node = nil
    }
}
