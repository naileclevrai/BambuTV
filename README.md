<p align="center"><img src="docs/images/hero.jpg" alt="BambuTV on a television: P2S camera, progress, temperatures and AMS"></p>

<p align="center"><b>Your Bambu Lab, live on the big screen.</b><br>English · <a href="README.fr.md">Français</a></p>

BambuTV shows the camera and current print of a **Bambu Lab P2S** (with **AMS 2 Pro**) in a Smart TV browser. It runs at home, on a Raspberry Pi 3B+ or a PC.

- **Native camera** in 1080p over WebRTC, with no re-encoding
- **Everything at a glance**: progress, finish time, layers, temperatures, fans, filaments, drying and alerts
- **Made for a remote**: OK for full screen, Back to return
- **Bambu Cloud stays on**: BambuTV only reads, it never sends print commands
- **Fully local**: no third-party service, and the access code never leaves the server
- **Light**: about 40 MB of memory on a Raspberry Pi 3B+

![Full-screen camera mode](docs/images/fullscreen.jpg)

*Real captures from a printing P2S. The machine's identification label has been removed.*

> Tested on a P2S, firmware 01.03.00.00, with one AMS 2 Pro. Other models are not supported yet. The interface is currently in French.

## 1. Prepare the printer

On the P2S screen, in the **LAN Only** settings:

1. Turn on **LAN Only Liveview**. It opens the camera on port 322.
2. Leave **LAN Only mode off**, otherwise the cloud and Handy stop working.
3. Note the **access code**.

Developer mode is not needed. Reserve the printer's IP address in your router.

## 2. Configure

Copy `.env.example` to `.env` and fill it in:

| Variable | Purpose | Default |
|---|---|---|
| `PRINTER_IP` | P2S IP address | required |
| `PRINTER_SERIAL` | Serial number, checked against the TLS certificate | required |
| `PRINTER_ACCESS_CODE` | Access code shown on the screen | required |
| `HTTP_PORT` | Interface port | `8080` |
| `WEBRTC_PORT` | WebRTC video port, UDP and TCP | `8555` |
| `LAN_IP` | IP of the machine running BambuTV | automatic |
| `GO2RTC_PATH` | Path to go2rtc | next to the app |

`.env` holds a secret. It is already in `.gitignore`: never publish it.

## 3. Install

### Raspberry Pi 3B+ (64-bit, with Docker)

Nothing is compiled on the Pi. From a Windows PC with [Go](https://go.dev/dl/) 1.26 or newer:

```powershell
./build.ps1
ssh USER@PI_ADDRESS "mkdir -p bambutv/dist"
scp -r dist/linux-arm64 USER@PI_ADDRESS:bambutv/dist/
scp Dockerfile .dockerignore docker-compose.yml .env USER@PI_ADDRESS:bambutv/
ssh USER@PI_ADDRESS "cd bambutv && chmod +x dist/linux-arm64/* && chmod 600 .env && docker compose up -d --build"
```

The container runs as UID 1000, which must be able to read `.env`.

### Windows 11

1. Run `./build.ps1`.
2. Copy `.env` to `dist/windows-amd64/`.
3. Start `bambutv.exe` and allow **private** networks in the firewall, for both the app and `go2rtc.exe`.

## 4. Open it on the TV

Go to `http://SERVER_ADDRESS:8080` in the TV browser.

| Key | Action |
|---|---|
| OK | Full-screen camera, or alert details when alerts are selected |
| Arrows | Move between the camera and alerts |
| Back | Leave full screen or details |

If the TV does not support WebRTC, the video switches to MSE, then HLS, with a little more delay.

## Troubleshooting

| Problem | Fix |
|---|---|
| Camera disabled | Turn on LAN Only Liveview. If port 322 stays closed, restart the printer when it is not printing. |
| Access code refused | Copy the code from the printer screen again, then restart BambuTV. |
| Serial number does not match | Fix `PRINTER_SERIAL`, or `PRINTER_IP` if the address changed. |
| Printer offline | Check the IP address and that port 8883 is reachable. |
| No video on the TV only | Check the firewall (port 8555, UDP and TCP) and `LAN_IP`. |

## P2S protocol notes

Observed on a P2S (internal model `N7`), firmware **01.03.00.00**, in cloud mode:

| Topic | Finding |
|---|---|
| Video | RTSPS, port **322**, path `/streaming/live/1`, user `bblp`, password = access code, Digest authentication. Closed until LAN Only Liveview is on. |
| Telemetry | MQTT over TLS, port **8883**, same credentials, topic `device/<serial>/report`. |
| Certificate | Signed by "BBL Device CA **N7-V2**", common name = serial number. BambuTV checks both before sending the code over MQTT. |
| TLS | ha-bambulab reports that firmware 01.02.00.00 hangs on TLS 1.3. 01.03 accepts it, but MQTT stays on TLS 1.2 to work with both. |
| Temperatures | Packed in 32 bits: target in the high half, reading in the low half. |
| Fans | In `device.airduct.parts`. Optional fans are listed only when fitted. |
| AMS 2 Pro | Humidity in `humidity_raw` (%), drying time in `dry_time` (minutes), drying state in bits 4 to 7 of `info`. |

## Architecture

```
P2S ──MQTT/TLS 8883──► BambuTV (Go) ────SSE─────────────► browser
P2S ──RTSPS 322──────► go2rtc (local API) ─WebRTC/MSE/HLS► browser
```

The camera is read only while a screen is watching, and only once however many screens there are.

**Security**: the interface has no password, so anyone on your network can view it. Do not expose its ports to the internet. go2rtc does not verify the video stream's certificate, but Digest authentication does not send the code in clear text.

## Development

```powershell
go test ./...
```

Tests use a real MQTT capture from a P2S with an AMS 2 Pro, published by ha-bambulab, and a fake TLS printer. The app itself contains no simulated data.

## Credits

- [go2rtc](https://github.com/AlexxIT/go2rtc) (MIT): video and the `video-rtc.js` player
- [ha-bambulab](https://github.com/greghesp/ha-bambulab) (MIT): P2S capture, Bambu certificates, error texts
- [Bambuddy](https://github.com/maziggy/bambuddy) and [OpenBambuAPI](https://github.com/Doridian/OpenBambuAPI): protocol references

## License

[MIT](LICENSE). BambuTV is an independent NailecLabs project, not affiliated with Bambu Lab. "Bambu Lab" is a trademark of its owner.
