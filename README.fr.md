<p align="center"><img src="docs/images/hero.jpg" alt="BambuTV sur une télévision : caméra de la P2S, progression, températures et AMS"></p>

<p align="center"><b>Ta Bambu Lab en direct sur la télé.</b><br><a href="README.md">English</a> · Français</p>

BambuTV affiche la caméra et l'impression en cours d'une **Bambu Lab P2S** (avec **AMS 2 Pro**) dans le navigateur d'une Smart TV. Il tourne chez toi, sur un Raspberry Pi 3B+ ou un PC.

- **Caméra native** en 1080p par WebRTC, sans réencodage
- **Tout d'un coup d'œil** : progression, heure de fin, couches, températures, ventilateurs, filaments, séchage et alertes en français
- **Pensé pour la télécommande** : OK pour le plein écran, Retour pour revenir
- **Bambu Cloud reste actif** : BambuTV ne fait que lire, il n'envoie aucune commande d'impression
- **100 % local** : aucun service tiers, et le code d'accès ne quitte jamais le serveur
- **Léger** : environ 40 Mo de mémoire sur un Raspberry Pi 3B+

![Mode caméra plein écran](docs/images/fullscreen.jpg)

*Captures réelles d'une P2S en cours d'impression. L'étiquette d'identification de la machine a été effacée.*

> Testé sur une P2S, firmware 01.03.00.00, avec un AMS 2 Pro. Les autres modèles ne sont pas pris en charge pour l'instant.

## 1. Préparer l'imprimante

Sur l'écran de la P2S, dans les réglages **LAN Only** :

1. Active **LAN Only Liveview** (ouvre la caméra sur le port 322).
2. Laisse le mode **LAN Only désactivé**, sinon le cloud et Handy sont coupés.
3. Note le **code d'accès**. Il change si tu l'actualises sur l'écran.

Le mode développeur n'est pas nécessaire. Réserve l'adresse IP de l'imprimante dans le DHCP de ta box.

## 2. Configurer

Copie `.env.example` en `.env` puis remplis-le :

| Variable | Rôle | Défaut |
|---|---|---|
| `PRINTER_IP` | Adresse IP de la P2S | obligatoire |
| `PRINTER_SERIAL` | Numéro de série, vérifié dans le certificat TLS | obligatoire |
| `PRINTER_ACCESS_CODE` | Code d'accès affiché sur l'écran | obligatoire |
| `HTTP_PORT` | Port de l'interface | `8080` |
| `WEBRTC_PORT` | Port vidéo WebRTC, UDP et TCP | `8555` |
| `LAN_IP` | IP de la machine qui héberge le dashboard | automatique |
| `GO2RTC_PATH` | Chemin de go2rtc | à côté de l'application |

`.env` contient un secret : ne le publie pas (il est déjà dans `.gitignore`).

## 3. Installer

### Raspberry Pi 3B+ (Raspberry Pi OS ou Debian 64 bits, avec Docker)

Le Pi ne compile rien. Depuis le PC, dans le dossier du projet :

```powershell
./build.ps1
ssh UTILISATEUR@IP_DU_PI "mkdir -p bambutv/dist"
scp -r dist/linux-arm64 UTILISATEUR@IP_DU_PI:bambutv/dist/
scp Dockerfile .dockerignore docker-compose.yml .env UTILISATEUR@IP_DU_PI:bambutv/
ssh UTILISATEUR@IP_DU_PI "cd bambutv && chmod +x dist/linux-arm64/* && chmod 600 .env && docker compose up -d --build"
```

Le conteneur tourne avec l'UID 1000, qui doit pouvoir lire `.env`. Il redémarre avec le Pi. Si tu changes `HTTP_PORT`, le contrôle de santé suit automatiquement.

| But | Commande sur le Pi, dans `~/bambutv` |
|---|---|
| État | `docker compose ps` |
| Journal | `docker compose logs -f` |
| Appliquer un changement de `.env` | `docker compose up -d --force-recreate` |
| Arrêter | `docker compose down` |

### Windows 11

1. Lance `./build.ps1` (nécessite [Go](https://go.dev/dl/) 1.26 ou plus récent).
2. Copie `.env` dans `dist/windows-amd64/`.
3. Lance `bambutv.exe` et autorise les réseaux **privés** dans le pare-feu, pour l'application et pour `go2rtc.exe`.

Pour un démarrage automatique, crée un raccourci dans le dossier ouvert par `shell:startup`.

## 4. Ouvrir sur la TV

Dans le navigateur de la TV : `http://IP_DU_SERVEUR:8080`

| Touche | Action |
|---|---|
| OK | Caméra en plein écran, ou détail des alertes si elles sont sélectionnées |
| Flèches | Passer de la caméra aux alertes |
| Retour | Quitter le plein écran ou le détail |

La vidéo utilise WebRTC. Si la TV ne le gère pas, elle passe seule en MSE, puis en HLS, avec un peu plus de latence.

## Dépannage

| Message | Solution |
|---|---|
| Caméra locale désactivée | Active LAN Only Liveview. Si le port reste fermé, redémarre l'imprimante hors impression. |
| Code d'accès refusé | Recopie le code affiché sur l'écran, puis relance l'application. |
| Le numéro de série ne correspond pas | Corrige `PRINTER_SERIAL`, ou `PRINTER_IP` si l'adresse a changé. |
| Certificat non reconnu | Un nouveau firmware utilise peut-être une nouvelle autorité : mets à jour `internal/printer/bbl-ca.pem`. |
| Imprimante hors ligne | Vérifie l'IP et que le port 8883 est joignable. |
| Vidéo absente sur la TV seulement | Vérifie le pare-feu (port 8555, UDP et TCP) et `LAN_IP`. |

## Spécificités de la P2S

Constatées sur une P2S (modèle interne `N7`), firmware **01.03.00.00**, en mode cloud :

| Sujet | Constat |
|---|---|
| Vidéo | RTSPS, port **322**, chemin `/streaming/live/1`, utilisateur `bblp`, mot de passe = code d'accès, authentification Digest (serveur LIVE555). Port fermé tant que LAN Only Liveview est inactif. |
| Télémétrie | MQTT sur TLS, port **8883**, mêmes identifiants, sujet `device/<série>/report`. |
| Certificat | Signé par « BBL Device CA **N7-V2** », nom commun = numéro de série. L'application vérifie les deux avant d'envoyer le code par MQTT. |
| TLS | ha-bambulab signale que le firmware 01.02.00.00 se bloque en TLS 1.3. La 01.03 l'accepte sur 8883 et 322, mais le MQTT reste limité à TLS 1.2 par sécurité. |

Différences avec les X1 et P1, prises en compte :

- Températures compactées sur 32 bits (`device.*.info.temp` : consigne en haut, mesure en bas). La chambre est dans `device.ctc`.
- Ventilateurs dans `device.airduct.parts`. Le ventilateur auxiliaire gauche et l'extraction n'apparaissent que si les kits sont montés.
- AMS 2 Pro : humidité réelle dans `humidity_raw` (%), séchage dans `dry_time` (minutes) et dans les bits 4 à 7 de `info`.
- La quantité restante n'existe que pour les bobines avec puce RFID Bambu.

## Architecture

```
P2S ──MQTT/TLS 8883──► bambutv ──SSE──────────────► navigateur
P2S ──RTSPS 322──────► go2rtc (API locale) ─WebRTC/MSE/HLS──► navigateur
```

| Dossier | Rôle |
|---|---|
| `internal/config` | Lecture de `.env` |
| `internal/printer` | MQTT, décodage P2S et AMS, textes d'erreur en français |
| `internal/video` | Supervision de go2rtc et proxy vidéo restreint |
| `internal/web` | Interface intégrée au binaire et télémétrie |

La caméra n'est sollicitée que lorsqu'un écran regarde, et un seul flux est lu quel que soit le nombre d'écrans.

**Sécurité** : l'interface n'a pas de mot de passe, donc toute personne sur ton réseau peut la voir. N'ouvre pas ces ports sur Internet. go2rtc ne vérifie pas le certificat du flux vidéo, mais l'authentification Digest n'envoie pas le code en clair.

## Développement

```powershell
go test ./...
```

Les tests utilisent une vraie capture MQTT de P2S avec AMS 2 Pro (`internal/printer/testdata`) et une fausse imprimante TLS. L'application elle-même ne contient aucune donnée simulée.

Pour voir l'interface sans imprimante :

```powershell
$env:BANC_PORT = '18080'; $env:GO2RTC_PATH = "$PWD/dist/windows-amd64/go2rtc.exe"; $env:VIDEO_SOURCE = 'rtsp://...'
go test ./internal/printer -run TestBanc -timeout 0
```

## Sources

- [ha-bambulab](https://github.com/greghesp/ha-bambulab) (MIT) : capture P2S, certificats Bambu, textes d'erreur
- [Bambuddy](https://github.com/maziggy/bambuddy) (AGPL) : comportements P2S, consulté comme documentation, aucun code repris
- [OpenBambuAPI](https://github.com/Doridian/OpenBambuAPI) : protocole MQTT
- [go2rtc](https://github.com/AlexxIT/go2rtc) (MIT) : vidéo et lecteur `video-rtc.js`

Licences : `third_party/LICENSES.txt`.

## Licence

[MIT](LICENSE). BambuTV est un projet indépendant de NailecLabs, sans lien avec Bambu Lab. « Bambu Lab » est une marque de son propriétaire.
