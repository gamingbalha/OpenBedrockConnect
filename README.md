# Open Bedrock Connect

**Join the Minecraft Bedrock servers you choose, even from a console.**

On Switch, PlayStation and Xbox, Minecraft only offers a few featured servers. There is no field for the address of any other server. Open Bedrock Connect runs in your home network and shows your servers as LAN worlds, which are worlds that the game finds in your own network. You tap the world, and your console goes on to the real server. You change nothing on the console.

**Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft.**

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/web-dark.png">
    <img src="docs/images/web-light.png" width="70%" alt="The web page of the Debian service with three saved servers. Two are switched on and say: Consoles can join.">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-dark.png">
    <img src="docs/images/app-light.png" width="20%" alt="The Android app with two saved servers. One is switched on and stops by itself at 7:44 PM.">
  </picture>
</p>

The servers in the pictures are only examples. This project has no connection with them.

## Two versions

You only need one of them.

| | Debian service | Android app |
|---|---|---|
| **Good for** | At home, running all the time | Away from home, for example at a friend's house |
| **Runs on** | A small server with Debian 12 or 13, for example a Proxmox container | A phone with Android 8 or newer |
| **You use** | A web page in your home network | The app itself |
| **A world stops** | When you switch it off. It comes back after a restart | After a time you choose, or when you leave the WiFi |

Both can show several servers at once. You can copy your list of servers from one to the other as a file.

## What you need

* **The same network** as the service or the phone. The phone's own hotspot works too.
* **A Microsoft account.** You must be signed in to it in Minecraft.
* **On PlayStation, an active PS Plus subscription.** Without it, the PlayStation 4 in the tests showed no LAN worlds at all.
* **A server with HTTPS and a valid certificate** for exactly the address you typed in. The certificate proves to the console that it reached the right server. Only the owner of the server can set this up. Open Bedrock Connect checks it for you: it shows "Consoles can join", or the reason why not.
* **The right Minecraft version.** This release supports 1.26.70. After an update of Minecraft you may need an update of Open Bedrock Connect too.

Consoles have needed HTTPS since Minecraft 1.26.70. This comes from tests, an official statement by Mojang was not found (December 2026).

## Install the Debian service

It takes about 5 minutes (estimate). Run this as root on a machine in the same network as your consoles:

```bash
mkdir -p /root/obc && cd /root/obc
from=https://github.com/gamingbalha/OpenBedrockConnect/releases/latest/download
wget -N $from/obc-linux-$(dpkg --print-architecture) $from/{install.sh,uninstall.sh,obc.service,SHA256SUMS}
sha256sum --check --ignore-missing SHA256SUMS && bash install.sh
```

At the end you see a password and the address of your web page. The [guide for Debian](docs/install.md) explains every step, updates, removing it, and what to do if something does not work.

## Install the Android app

1. Open the [newest release](https://github.com/gamingbalha/OpenBedrockConnect/releases/latest) on your phone and tap the file that ends in `.apk`.
2. Allow your browser to install apps when Android asks.
3. Open the app, add a server and turn on its switch.

The [guide for the app](docs/android.md) explains the questions Android asks, updates, and what to do if something does not work.

## For home networks only

* **Never open its ports to the internet.** Open Bedrock Connect needs no port forwarding in your router.
* The service refuses every request from outside a home network. The web page has a password and uses HTTPS. The service runs as its own user with as few rights as possible.
* It never asks for a Microsoft account. What a console sends about its account while joining is neither stored nor passed on.
* Everyone in your network can see and join your LAN worlds, because LAN worlds have no password.
* It asks GitHub whether a newer version is out, at most once a day and only while you have the web page or the app open. GitHub sees your internet address then, as every website does. You can switch this off in the menu.

## What was tested

* **Works:** Nintendo Switch 2, PlayStation 4 and Minecraft on Windows found the worlds and joined real servers. The service ran in a Debian container on Proxmox, the app on a Samsung phone with Android 16.
* **Not tested:** Xbox, PlayStation 5 and the first Nintendo Switch. The program for ARM machines such as a Raspberry Pi was built, but never run.

If you try one of these, please [tell us](https://github.com/gamingbalha/OpenBedrockConnect/issues) how it went.

## How it works

1. While the Friends page is open, the console searches the network for LAN worlds.
2. Open Bedrock Connect answers with one world for each server you switched on.
3. When you join, you stand in an empty world for about a second.
4. Then Open Bedrock Connect sends the game's own Transfer message, which tells the console to go on to the real server. From there on, the console talks to that server directly. No game data passes through Open Bedrock Connect.

## Build it yourself

The Debian service needs only [Go](https://go.dev/dl/) 1.26 or newer:

```bash
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o obc-linux-amd64 ./cmd/obc
```

The app also needs Android Studio with the NDK 28.2.13676358 and the build tools 36.0.0. So far it was only built on Windows:

```powershell
cd android; .\gradlew.bat :app:assembleDebug
```

## Questions and problems

* **Something does not work?** Look at the end of the [guide for Debian](docs/install.md) or the [guide for the app](docs/android.md) first. Then open an [issue](https://github.com/gamingbalha/OpenBedrockConnect/issues). Issues are public, so leave out passwords and the address of your home.
* **You found a security hole?** Please [report it privately](https://github.com/gamingbalha/OpenBedrockConnect/security/advisories/new) and not in an issue.
* **Anything else?** [www.ben-makes.com](https://www.ben-makes.com)

[Pugmatt/BedrockConnect](https://github.com/Pugmatt/BedrockConnect) has a similar name, but is a different project. It reaches other servers through the DNS settings of the console.

## Licences

Open Bedrock Connect has the [MIT License](LICENSE), copyright © 2026 Ben Kasdaoui. You may use, change and share it, as long as you keep that notice.

It stands on the work of others, above all [gophertunnel](https://github.com/Sandertv/gophertunnel), [go-nethernet](https://github.com/df-mc/go-nethernet), [Pion](https://github.com/pion/webrtc) and the font [DM Sans](https://github.com/googlefonts/dm-fonts). Their licences and all others are in [licences/licences.txt](licences/licences.txt), and in the menu of the web page and of the app.
