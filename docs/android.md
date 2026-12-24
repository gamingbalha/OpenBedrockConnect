# The Android app

The app shows your saved Bedrock servers as LAN worlds on the consoles in the same WiFi as your phone. It is meant for when you are away from home. At home, the Debian service does the same.

You need Android 8 or newer. Installing takes about 5 minutes (estimate).

## Install it

The app is not in the Play Store. You download it here and install it by hand.

1. On the phone, open the [newest release](https://github.com/gamingbalha/OpenBedrockConnect/releases/latest). Under Assets, tap the file that ends in `.apk`.
2. Tap the download when it is finished.
3. Android asks whether your browser may install apps, because this app does not come from the Play Store. Allow it. You can take it back afterwards.
4. Play Protect (Google's virus check) may say that it doesn't know the app. It says that about every app it has never seen. If it offers a scan, you can let it scan the app. That sends the app to Google.
5. Tap Install.

**On a Samsung phone**, a protection called Auto Blocker can stop this. It blocks apps that don't come from a store. On models that came out with One UI 6.1.1 it is on from the start.

* Switch it off under Settings, Security and privacy, Auto Blocker.
* Switch it on again when the app is installed. While it is on, the app can't be updated, so switch it off once more for each update.

Source: [Samsung's page about Auto Blocker](https://www.samsung.com/uk/support/mobile-devices/protect-your-galaxy-device-with-the-new-auto-blocker-feature/).

**Updates:** the app does not update itself, but it says when a newer version is out. Tap `Download` there and install the file the same way over the old one. Your servers stay. Running worlds stop, so switch them on again.

**Remove it:** like any other app. That deletes your servers and all keys on the phone. Export your servers first (Menu, Export servers) if you want to keep them.

**Is it the real app?** Android only accepts an update that was signed with the same key as the app before it. Before the first installation you can check the file on a PC:

* Its SHA-256 checksum must be the one in the file `SHA256SUMS` of the same release.
* `apksigner verify --print-certs` must show the certificate `3485fb7dafa27410adbfae90361a60db2e434456decd574adf3d4bfb406ff602`. It is the same for every version.

## First start

1. Open the app and tap `Add server`. Type a name, the address and the port, then tap `Save`.

   If your servers are already on the Debian web page, choose Export servers there, copy the file to the phone and choose Import servers in the app's menu.

2. Turn on the switch next to the server. Android now asks up to two questions:

| Question | Since | Why | If you refuse |
|---|---|---|---|
| Find and connect to nearby devices | Android 17 | Without it, Android blocks everything between the app and your consoles | It can't work. The app says so and opens the right settings page |
| Send notifications | Android 13 | The notification shows that worlds are running and has the button `Stop all` | Everything works, you just don't see the notification |

   On Android 16 you only get the second question.

3. On the console, open Minecraft, choose Play, then Friends. Your server is listed under LAN. This can take 10 seconds.

## When worlds stop by themselves

You choose this in the app under Menu, Settings. It applies to all servers.

* **After a time** (this is set at the start, with 2 hours): each world stops this long after you switched it on. You can pick 15 or 30 minutes, or 1, 2, 4 or 8 hours.
* **After a player has joined:** the world stops one minute after the first player was sent to the server. A second player can still follow in that minute.
* **Always on:** worlds run until you stop them. In our test, a phone with its screen off lost about 3 percent of its battery per hour.

The app then says which servers stopped and why. If you change the setting while worlds run, the time starts anew for them.

**In all three cases** every world stops one minute after the phone has left the WiFi, and at once when you swipe the app away. That way your servers don't show up in the next WiFi. After a restart of the phone nothing runs either.

Stopping a world never interrupts a game. The console is connected to the real server by then.

## If something does not work

**The world does not show up**

* Phone and console must be in the same WiFi. Or turn on the phone's hotspot and connect the console to it. The console then uses your mobile data.
* Close Minecraft on the phone. Both use the same port (UDP 7551).
* Some guest and school networks keep devices apart. Use the hotspot there.
* Switch off VPN and ad blocker apps on the phone.
* PlayStation needs an active PS Plus subscription.
* It disappears when the screen is off? Allow the app unrestricted battery use in Android's settings.

**Joining fails**

* If a server says "Consoles can't join", the reason is below it. Since Minecraft 1.26.70, consoles only join servers that have HTTPS with a trusted certificate for exactly the address you typed in.
* After a Minecraft update, the app may need an update too. It tells you when there is one.

## Good to know

* Everyone in the same WiFi can see and join your running worlds, and so learn the server's address. LAN worlds have no password. In someone else's WiFi, switch them on only while you need them.
* If the phone changes to another WiFi with the same address range within one minute, the app does not notice it, and the worlds go on there.
* The app stores no passwords or accounts. Your servers and keys stay on the phone and are left out of Android's backups. To move to a new phone, use Export servers and Import servers.
* The app sends nothing to its makers. It talks to the consoles in your network, to the servers you added, and to GitHub.
* It asks GitHub whether a newer version is out, at most once a day and only while the app is open. GitHub sees your internet address then, as every website does. You can switch this off under Menu, Update notices.
* The licences of the software inside the app are under Menu, Help, Licences.

## From 2027: Google's check of app makers

Google plans that Android worldwide only installs apps whose maker it has checked. It has announced this for 2027. Apps you install by hand are not affected yet (as of 2026-12-23).

The maker of this app is not registered with Google. If that stays so, two ways to install or update it remain:

| Way | Good | Bad |
|---|---|---|
| By cable from a PC, with the command `adb install -r` | Works at once | You need a PC each time |
| Google's "advanced flow" on the phone | Once per phone, then tapping the file works | You wait one day while setting it up |

Source: [Google's page about developer verification](https://developer.android.com/developer-verification).

## What was tested

* **On virtual phones with Android 16 and Android 17:** all screens, starting and stopping, both questions, and a simulated console that finds a world and is sent to the server, also with the screen off and the phone in deep sleep. Updates over an older version kept the servers.
* **On a real phone (Samsung, Android 16, 2026-12-23):**
  * One hour with the screen off and without a charger: a PC that searched like a console found the world every minute, and Switch 2 and PS4 both joined. The battery went from 81 to 78 percent.
  * The world stopped by itself after the 2 hours that were set.
  * With WiFi off and only mobile data, the app refused to start a world.
  * With the phone's hotspot, the Switch 2 found the world and joined. The world then stopped by itself, and the game went on.
  * An update over an older version kept the servers.
* **Not yet on a real phone:** `Stop all` in the notification, swiping the app away, leaving the WiFi while worlds run, Minecraft open on the same phone, guest WiFi and VPN.
