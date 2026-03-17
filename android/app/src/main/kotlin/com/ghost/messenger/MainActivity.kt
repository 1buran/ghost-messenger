package com.ghost.messenger

import android.os.Bundle
import android.util.Log
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.appcompat.app.AppCompatActivity
import ghost.Ghost

class MainActivity : AppCompatActivity() {
    private var webView: WebView? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Log.d("GHOST", "MainActivity onCreate started")

        try {
            // 1. Run core (Go)
            val port = Ghost.startNode()
            Log.d("GHOST", "Go-core is listening on: $port")

            // 2. Create WebView in main thread
            webView = WebView(this)
            webView?.let { view ->
                view.settings.javaScriptEnabled = true
                view.settings.domStorageEnabled = true // JS libs need it
                view.webViewClient = WebViewClient()

                setContentView(view)

                if (port > 0) {
                    val url = "http://127.0.0.1:$port"
                    Log.d("GHOST", "Get URL: $url")
                    view.loadUrl(url)
                } else {
                    view.loadData("<h1>Ошибка порта: $port</h1>", "text/html", "UTF-8")
                }
            }
        } catch (e: Exception) {
            Log.e("GHOST", "Kotlin exception: ${e.message}")
            e.printStackTrace()
        }
    }
}
