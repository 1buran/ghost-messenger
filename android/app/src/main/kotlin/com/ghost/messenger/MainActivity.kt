package com.ghost.messenger

import android.content.Context
import android.net.wifi.WifiManager
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.appcompat.app.AppCompatActivity
import ghost.Ghost

class MainActivity : AppCompatActivity() {
    private var view: WebView? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Log.d("GHOST", "MainActivity onCreate started")

        // mDNS required    :
        val wifiManager = getSystemService(Context.WIFI_SERVICE) as WifiManager
        val lock = wifiManager.createMulticastLock("p2p_lock")
        lock.acquire()

        // 1. Run core (Go)
        val intent = Intent(this, P2PService::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            startForegroundService(intent)
        } else {
            startService(intent)
        }

         // 2. WebView Init
        view = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            webViewClient = WebViewClient()
        }
        setContentView(view!!)

        val port = Ghost.startNode(filesDir.absolutePath)
        if (port > 0) {
            view?.loadUrl("http://127.0.0.1:$port")
        }
    }
}
