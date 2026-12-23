package org.openbedrockconnect.app

import android.app.Application

class ObcApplication : Application() {
    val engine by lazy { Engine(this) }
}
