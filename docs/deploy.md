# Deploying getaload

Two first-class ways to run it: the **native binary** with systemd (VPS, home server, Raspberry Pi)
or **Docker**. Both give the same server, API, web client and CLI.

## 1. Native install (Linux with systemd)

Supported: x86-64, arm64 (Raspberry Pi 4/5 with a 64-bit OS), armv7 (32-bit Pi OS).
Needs `tar`, `sha256sum` and `openssl` (preinstalled on most distributions) and root.

```sh
curl -fsSL https://github.com/sadatdaniel/getaload/releases/latest/download/install.sh | sudo sh
```

The installer verifies the release signature and checksum, creates a `getaload` system user, installs
`/opt/getaload/bin/getaload` (linked as `/usr/local/bin/getaload`), writes `/etc/getaload/config.yaml`, creates the
**command-line token** (printed once; for scripts), asks for **your name and a 4-digit PIN** (the first
user), prints an **admin code** (gives one device server control, see below), starts the `getaload` service and prints **how to connect**: the
address, the certificate fingerprint and the ports to open. `sudo getaload connect` shows that again.
Without a terminal (cloud-init, CI) pass `--user NAME --pin NNNN`, or add the user later with `sudo getaload user add NAME`.

Options (or the matching `GETALOAD_*` environment variables):

| Option | Default | Meaning |
|---|---|---|
| `--access lan` | lan | HTTPS with a self-signed certificate on port 5623 (pinned by fingerprint) |
| `--access domain --domain dl.example.com` | | Automatic Let's Encrypt certificate on port 443 |
| `--access proxy` | | Plain HTTP on 127.0.0.1:5623 for a reverse proxy, Cloudflare Tunnel or Tailscale |
| `--port N` | 5623 | Port for `lan` and `proxy`. 5623 is "LOAD" on a phone keypad; if another program already uses it, the installer says which one and takes the next free port (a port you chose with `--port` stops the install instead). Servers installed before v0.2.2 keep their port (usually 8080). The Docker image listens on 5623 from v0.2.3 (before: 8080; change the mapping to `5623:5623`) |
| `--downloads-dir DIR` | /srv/getaload/downloads | Where downloads go |
| `--data-dir DIR` | /var/lib/getaload | Database, tools, certificates |
| `--version vX.Y.Z` | latest | A specific release |
| `--no-start` | | Install without starting |
| `--user NAME --pin NNNN` | asked | The first user; `GETALOAD_USER`, `GETALOAD_PIN` work too |
| `--yes` | | No questions (without `--user`, add users later) |

The installer also installs ffmpeg with the system package manager (skip with `--no-ffmpeg`); the
other helper tools (yt-dlp, deno, rclone) are installed and kept up to date by getaload itself.

Re-running the installer upgrades or repairs and keeps your config, users and tokens (it asks nothing).

**Upgrading from download_me_not** (the name before 2026-10-14, command `dmn`): run the one-liner once. It moves
`/etc/dmn`, `/var/lib/dmn`, the `dmn` service user and the service over to `getaload`, keeps your users, sign-ins and
downloads (the download folder stays where it is), and leaves `dmn` as an alias for the `getaload` command. Old
servers cannot update themselves across the rename, so this one step is by hand.
To start from scratch: `... | sudo sh -s -- --uninstall --purge`, then install again (downloads stay).

Service: `systemctl status getaload`, logs: `journalctl -u getaload -f`.

## 2. Docker

```sh
# compose.yaml from this repository
docker compose up -d
docker compose logs getaload          # first start prints the command-line token once
docker compose exec getaload getaload user add NAME    # the first user; asks for a PIN
docker compose exec getaload getaload connect          # address, fingerprint and the ports to open
```

The image (amd64, arm64, armv7) contains ffmpeg, yt-dlp, rclone and deno. The helper tools are
copied into the `data` volume on the first start and update themselves daily there; update the
server itself by pulling the new image: `docker compose pull && docker compose up -d`.

To use a host folder for downloads, replace the `downloads` volume with e.g.
`/srv/media:/downloads` and `chown 1000 /srv/media` (the container runs as uid 1000).

## 3. First use and users

1. **Connect**: in the Android app (Add server) or a browser, open `https://<server>:5623/`. Use the server's
   **public** IP or domain; a `10.x` / `192.168.x` address only works on the same network. With the
   self-signed certificate the app and the browser show its fingerprint once: it must match the one the
   installer or `sudo getaload connect` printed.
2. **Sign in**: tap your name and enter your PIN. Each device gets its own token and stays signed in;
   Settings, Your account lists your devices and signs any of them out.
3. **Server control**: everyone is a plain user. Adding people, PIN resets, updates, add-ons and speed
   limits take **server control**: run `sudo getaload admin` on the server and enter the code it shows in the
   app (Settings, Server control). The code works once, for 10 minutes; the device keeps an admin key.
   `sudo getaload admin list` shows the devices with control, `sudo getaload admin remove NAME` takes it away
   (a lost phone); a device with control can do the same in Settings. Each person still connects their own
   Google Drive.
4. **Add the others**: on a device with server control, Settings, People on this server, Add a person; or
   `sudo getaload user add NAME` on the server. Users are strictly separate: own downloads
   (`<downloads>/users/<id>/`), files, links and watch progress; nobody sees anyone else's, not even with
   server control.
5. **PINs**: change your own in Settings, Your account. Five wrong tries lock a name for a minute,
   doubling up to an hour. Forgotten: a device with server control resets it (People on this server), or on the server
   `sudo getaload user pin NAME` (also unlocks). `sudo getaload user list`, `sudo getaload user remove NAME`.

**CLI**: on the server, run `getaload` with `sudo` (it uses `/etc/getaload/config.yaml` and keeps files owned by the
service user). To use the CLI as a user (here or from another computer), sign it in once:
`getaload --url https://<server>:5623 --fingerprint <sha256> login NAME` prints a token for `GETALOAD_TOKEN`.

**Tokens without a user** (`sudo getaload setup --name <name> --scope read|write|admin`) are for
scripts and server-wide settings: once users exist they no longer reach anyone's downloads or files.

## 4. Ports and firewall

| Port | Protocol | For |
|---|---|---|
| 5623 (or `--port`) | TCP | Web client and API (`lan`) |
| 443, 80 | TCP | Web client and API, certificate challenges (`domain`) |
| 42069 | TCP and UDP | Torrent peers (optional but much faster when open) |

**Oracle Cloud** needs two steps, because both the cloud network and the instance block ports:

1. **Console**: menu, Networking, **Virtual cloud networks**, pick the compartment and your VCN, tab
   **Subnets**, your subnet (the instance page shows it under *Primary VNIC*), **Default Security List**,
   **Security rules** (or *Ingress Rules*), **Add Ingress Rules**:
   - Stateless off, Source Type CIDR, Source CIDR `0.0.0.0/0`, IP Protocol **TCP**, Destination Port `5623`
   - **+ Another Ingress Rule**: TCP, Destination Port `42069`
   - **+ Another Ingress Rule**: UDP, Destination Port `42069`
   (A network security group on the instance's VNIC works too; rules from both apply.)
2. **On the VM** (rules go above Oracle's REJECT rule and survive reboots):
   `sudo iptables -I INPUT -p tcp --dport 5623 -j ACCEPT && sudo iptables -I INPUT -p tcp --dport 42069 -j ACCEPT && sudo iptables -I INPUT -p udp --dport 42069 -j ACCEPT && sudo netfilter-persistent save`
   Check: `sudo iptables -L INPUT -n --line-numbers | head -8` (the ACCEPT lines come before REJECT).
3. **Test** from the phone's browser: `https://<public IP>:5623/v1/health` shows `{"status":"ok",...}`
   after the certificate warning. If it times out, one of the two steps is missing; also try with the
   phone's VPN off. `sudo ss -ltnp | grep 5623` must show `0.0.0.0:5623`.

Port 5623 is open to the whole internet so the phone works on mobile data; every request still needs a
device token, PINs lock after five wrong tries, and the app pins the certificate.

Examples: `sudo ufw allow 5623/tcp && sudo ufw allow 42069` or
`sudo firewall-cmd --permanent --add-port=5623/tcp --add-port=42069/tcp --add-port=42069/udp && sudo firewall-cmd --reload`.

Check everything with `getaload doctor` (helper tools) and `getaload doctor --selftest` (download, stream and
torrent, all on the machine itself, no internet).

## 5. Optional setup

- **Google Drive**: create an OAuth client of type *TVs and Limited Input devices* in Google Cloud
  (Drive API enabled), enter its ID and secret under Settings → gdrive, turn gdrive on and press
  **Connect Google Drive**. Only files the app creates are visible to it (`drive.file` scope).
- **Sites that need a login** (e.g. YouTube asking a cloud server to "confirm you're not a bot"): export
  cookies.txt from a private browser window signed in to the site (close it right after), and import it in the
  app under Settings, **Site sign-ins**. Each user has their own; only their downloads use them (stored
  encrypted, sent only over HTTPS). Use a spare account.
- **Torrents through a VPN**: `sudo getaload config set providers.torrent.settings.bind wg0` (the VPN's
  interface), then `sudo systemctl restart getaload`. Peers and
  trackers use only that address, and torrents stop while it is down (kill switch). Or set `providers.torrent.settings.socks5`
  to `host:port`: then DHT and
  UDP are off and no port is open. Both are for torrents only: web and video downloads use the normal connection. Names
  of trackers are looked up with the server's own DNS, so point that at the VPN too.
- **Speed limits**: Settings → Network (with server control), or `getaload limits --down 10M --up 2M`. They count for web
  links, video sites and torrents together; watching and saving to a device keep their full speed.
- **Trash**: what people delete stays 7 days in `.getaload-trash` in their folder and goes earlier, oldest first, when a
  download needs the room. In the app: Files, Trash. Over SSH: `getaload trash`, `getaload trash restore <id>`,
  `getaload trash empty`, and `getaload rm --forever` to skip it.
- **Watching in a browser**: browsers play fewer formats than the apps, so the server repackages the rest while you watch
  (needs ffmpeg, which the installer adds). Video a browser cannot decode, such as HEVC in Firefox or old DivX files,
  has to be converted: switch that on with Settings → Server → Convert videos for browsers, or
  `sudo getaload config set playback.convert true` and a restart. It keeps the processor busy while someone watches.

## 6. Updates

- Server and web client (they are one program): when someone opens the web client, and once a day, the server looks for a
  new release. If nothing is downloading, uploading or playing, it installs it and the page opens again in the new
  version, about a minute later. Releases are signed; one that does not start is replaced by the previous version and not
  tried again by itself. Switch it off in Settings, Server, or with `getaload config set updates.server notify` (only say
  so) or `off`; by hand: `sudo getaload update apply`. Docker: pull the new image instead.
- Android app: looks once a day and shows a notice; Android asks before it installs.
- Helper tools: updated daily (`updates.tools: auto`), checksum-verified, previous copy kept
  (`getaload tools rollback yt-dlp`).

## 7. Configuration and files

| Path (native) | Content |
|---|---|
| `/etc/getaload/config.yaml` | Settings (`getaload config show --effective`), tokens are stored hashed |
| `/etc/getaload/secret.key` | Key for encrypted settings; back it up with the config |
| `/var/lib/getaload` | Database, managed tools, certificates, DHT cache |
| `/srv/getaload/downloads` | Downloads (yours; never removed by uninstall) |

Precedence: command-line flags > `GETALOAD_*` environment variables > config file > defaults.

## 8. Uninstall

```sh
sudo getaload uninstall                 # service and binary; keeps config, data and downloads
sudo getaload uninstall --purge         # also config and data
curl -fsSL https://github.com/sadatdaniel/getaload/releases/latest/download/install.sh | sudo sh -s -- --uninstall [--purge]   # same, if the binary is gone
docker compose down                # Docker; add -v to delete the volumes
```

The download folder is only deleted with `getaload uninstall --delete-downloads` after typing its path.
