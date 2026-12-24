# Installing Open Bedrock Connect on Debian (Proxmox LXC)

Open Bedrock Connect runs as a background service. It shows your saved Bedrock
servers as LAN worlds to every console on your home network, and you manage it
from a web page.

## What you need

- A Debian 12 or 13 LXC container (or any Debian machine) that is on the **same
  network as your consoles**. In Proxmox, its network card must be on the bridge
  (`vmbr0`), not behind NAT. Consoles only find LAN worlds on their own network.
- A root shell in the container.

## Install

Run each command as root.

1. Make a folder and download the files of the
   [newest release](https://github.com/gamingbalha/OpenBedrockConnect/releases/latest) into it:

   ```
   mkdir -p /root/obc && cd /root/obc
   from=https://github.com/gamingbalha/OpenBedrockConnect/releases/latest/download
   wget -N $from/obc-linux-$(dpkg --print-architecture) $from/{install.sh,uninstall.sh,obc.service,SHA256SUMS}
   ```

   This picks the right program for your machine by itself: `obc-linux-amd64` for a
   PC, `obc-linux-arm64` for a Raspberry Pi or other ARM machine with a 64 bit
   Debian. If `wget` is missing, run `apt update && apt install wget` first.

2. Check that nothing was damaged on the way:

   ```
   sha256sum --check --ignore-missing SHA256SUMS
   ```

   You should see four lines that end in `OK`. If one says `FAILED`, don't go on.
   Delete the folder with `rm -r /root/obc` and start again with step 1.

3. Install it:

   ```
   bash install.sh
   ```

4. The installer prints a **web password** in a box. Write it down.
5. It then prints one or more addresses like `https://192.168.1.20:8443`. Open one
   on your phone or PC. The browser warns that the connection is not private:
   that is expected, because the page made its own certificate. Choose
   "Advanced" → "Continue" once.
6. Log in, press **Add server** and save it, then turn on the switch in its row.
   The world shows up under "Friends" → LAN on your consoles.

The service starts again by itself after a reboot, with the same worlds running.

## Which servers consoles can join

Look at the server's row. Open Bedrock Connect checks this once a minute while
the switch is on.

* **Consoles can join**: the server meets the known requirement for consoles.
* **Consoles can't join**: the yellow text says why. The world still shows up,
  but joining it ends with an error such as "Door" or a NetherNet error.
* **Checking if consoles can join**: the first check is still running.
* **Not shown on consoles**: the switch is off, so nothing is checked.
* **Couldn't start**: the yellow text says why. See Troubleshooting below.

Since Minecraft 1.26.70, consoles only join a server that has **HTTPS with a
trusted certificate for exactly the address you typed in**. Three common cases:

* **"Its certificate is made out to ..."**: the server has another name that
  works. Example: `play.cubecraft.net` fails, `mco.cubecraft.net` works. Press
  **Edit** and use one of the names from the message.
* **"It has no HTTPS"**: only the owner of the server can fix this. A certificate
  belongs to a name, so a bare IP address like `192.168.1.50` is normally not
  enough. If it is your own Geyser server, follow
  [Geyser's HTTPS guide](https://geysermc.org/wiki/geyser/nethernet-https/).
* **"It gives no NetherNet answer"**: the server is offline, the address or port
  is wrong, or the server only offers the older way to connect.

**PlayStation** also needs an active PS Plus subscription. Without it, Minecraft
shows no LAN worlds at all.

## Update

When a newer version is out, the web page says so. Press **How to update** there. It
shows the commands and a button to copy them. They are steps 1 to 3 of the
installation, so you can also just do those again. Your servers and your password stay.

To find out, the service asks GitHub at most once a day, and only while the page is
open. GitHub sees your internet address then, as every website does. You can switch
this off under **Menu** → **Update notices**.

## Lost the password

Run as root:

```
/usr/local/bin/obc reset-password -data /var/lib/obc
```

It prints a new password. The service keeps running; just log in with the new one.

## Uninstall

Run `bash /root/obc/uninstall.sh` as root. It removes the service and asks whether
to delete your saved servers too (the default is to keep them).

## Troubleshooting

- **"UDP port 7551 is already in use"** on the page: another program is already
  answering consoles on this machine (often `obc-cli`, or a second copy of
  BedrockConnect). Stop it, then turn the server's switch on again, or press
  **Start all** (on a phone it is in the **Menu**).
- **"This container doesn't allow systemd's filesystem sandboxing; it was relaxed."**
  The container is unprivileged without nesting, so some protections were turned
  off for it. In Proxmox: container → Options → Features → tick **nesting**,
  restart the container, and run `bash /root/obc/install.sh` again to switch them back on.
- **The log says "is not a valid state file"**: the file with your saved servers
  is damaged (for example after a power cut). The service refuses to start so it
  never overwrites it. Move it aside and start again with an empty list:

  ```
  mv /var/lib/obc/state.json /var/lib/obc/state.json.broken
  systemctl restart obc
  ```

  Then add your servers again, or use **Menu** → **Import servers** if you saved
  an export.
- **Anything else**: see what the service says with

  ```
  journalctl -u obc -n 50 --no-pager
  ```
