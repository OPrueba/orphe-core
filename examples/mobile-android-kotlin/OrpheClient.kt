package com.example.orpheapp

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import mobile.EventHandler
import mobile.Mobile
import mobile.Node
import org.json.JSONObject
import java.io.File

/**
 * Example Kotlin wrapper demonstrating how an Android app integrates mobile/orphe-core.aar.
 */
class OrpheClient(private val context: Context) {
    private var node: Node? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    fun start(
        relay: String,
        identification: String,
        enableMDNS: Boolean = false,
        enableDHT: Boolean = false,
        onEvent: (String) -> Unit
    ) {
        require(relay.isNotBlank()) { "relay multiaddress is required" }
        require(identification.isNotBlank()) { "identification multiaddress is required" }
        val stateDir = File(context.filesDir, "orphe-core-state").apply { mkdirs() }
        val cfg = JSONObject().apply {
            put("state_dir", stateDir.absolutePath)
            put("relay", relay)
            put("identification", identification)
            put("mdns", enableMDNS)
            put("dht", enableDHT)
        }

        val handler = EventHandler { eventJson ->
            onEvent(eventJson)
        }
        node = Mobile.startJSON(cfg.toString(), handler)
        registerNetworkObserver()
    }

    fun peerID(): String = node?.peerID().orEmpty()

    fun pairingCode(): String =
        requireNotNull(node) { "Node is not running" }.pairingCode()

    /**
     * Dispatches any /api/v1/* request in-memory (no loopback management HTTP port required).
     */
    fun request(method: String, path: String, body: JSONObject? = null): String {
        val active = requireNotNull(node) { "Node is not running" }
        return active.request(method, path, body?.toString().orEmpty())
    }

    fun pair(pairingCode: String): String =
        request("POST", "/api/v1/peers", JSONObject().put("pairing_code", pairingCode))

    fun ping(peerID: String): String =
        request("POST", "/api/v1/peers/$peerID/ping")

    fun addForward(id: String, proto: String, listen: String, peerID: String, serviceID: String): String =
        request(
            "POST",
            "/api/v1/forwards",
            JSONObject()
                .put("id", id)
                .put("protocol", proto)
                .put("listen", listen)
                .put("peer_id", peerID)
                .put("service_id", serviceID)
        )

    fun refreshNetwork() {
        runCatching { node?.refreshNetwork() }
    }

    fun stop() {
        unregisterNetworkObserver()
        runCatching { node?.stop() }
        node = null
    }

    private fun registerNetworkObserver() {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                refreshNetwork()
            }
        }
        cm.registerDefaultNetworkCallback(cb)
        networkCallback = cb
    }

    private fun unregisterNetworkObserver() {
        val cb = networkCallback ?: return
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
        runCatching { cm?.unregisterNetworkCallback(cb) }
        networkCallback = null
    }
}
