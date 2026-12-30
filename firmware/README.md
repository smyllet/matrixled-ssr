# Firmware

Reçoit les frames du renderer par le [protocole device](../docs/PROTOCOL-DEVICE.md) et les affiche sur une dalle
HUB75.

Il est **minimal** : une dalle 64×32 sur une Adafruit MatrixPortal S3, le WiFi, l'adresse du renderer et le token
étant compilés dans le firmware. Il affiche les `FULL_FRAME` et les `DELTA_FRAME`, en `ws://` : ni bootstrap,
ni `STATUS_UPDATE`, ni mise à jour à distance.

**Un firmware antérieur à la réception des `DELTA_FRAME` est à reflasher** : il ferme la connexion à la première qu'il
reçoit, donc juste après la première image, puis recommence à chaque reconnexion.

## Installer

Tout passe par la ligne de commande de [PlatformIO](https://platformio.org/), sans extension d'éditeur :

```bash
uv tool install platformio
```

La première compilation télécharge la chaîne de compilation. Les tests demandent aussi un compilateur C++ sur
l'ordinateur, `sudo dnf install gcc-c++` sur Fedora.

Sous Linux, l'accès au port série demande d'appartenir au groupe `dialout`, puis de rouvrir la session :

```bash
sudo usermod -aG dialout "$USER"
```

Les [règles udev de PlatformIO](https://docs.platformio.org/en/latest/core/installation/udev-rules.html) ne suffisent
pas : elles couvrent la carte en mode bootloader, pas une fois le firmware lancé.

## Brancher

- La **carte** sur l'USB-C du PC : alimentation, flash et journal.
- La **dalle** sur sa propre alimentation **5 V 4 A**.
- La carte sur le connecteur HUB75 d'entrée de la dalle, qui relie aussi les masses.

**Débrancher le fil rouge 5V entre la carte et la dalle.** La borne 5V de la carte est une sortie, reliée
directement à l'USB : voir [HARDWARE.md](../docs/HARDWARE.md#branchement).

## Configurer

Toutes les commandes se lancent depuis `firmware/`.

```bash
cp include/settings.example.h include/settings.h
```

Créer dans le dashboard un device de 64×32, assigné au renderer qui va être lancé et à une scène de 64×32. Son token
n'est affiché qu'une fois.

Remplir `settings.h`, que git ignore : le WiFi, en 2,4 GHz uniquement, l'adresse du PC sur le réseau local et ce
token. Ces valeurs se retrouvent en clair dans le firmware compilé : ne pas le partager.

Lancer le renderer sur le PC, relié à la plateforme et ouvert au réseau local. `RENDERER_ENDPOINTS` porte l'adresse du
PC, `RENDERER_TOKEN` le token du renderer, décrit dans [son README](../renderer/README.md#lancer) :

```bash
cd ../renderer
RENDERER_LISTEN_ADDR=0.0.0.0:8889 RENDERER_ENDPOINTS=ws://192.168.1.10:8889/ \
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_… go run ./cmd/renderer
```

Le pare-feu du PC doit accepter le port TCP 8889.

## Compiler, flasher, suivre

```bash
pio run                   # compile
pio run -t upload         # compile et flashe
pio device monitor        # journal série, Ctrl+C pour quitter
```

Si la carte n'est pas trouvée ou refuse le flash, la passer en mode bootloader : maintenir **BOOT**, appuyer sur
**RESET** et le relâcher, puis relâcher **BOOT**. Relancer le flash, puis appuyer sur **RESET** si le firmware ne
démarre pas seul.

Un démarrage normal donne :

```
[boot] Firmware 0.1, 64x32 panel, test pattern displayed
[wifi] Connecting to "my-network"
[wifi] Connected, address 192.168.1.42
[renderer] Connecting to ws://192.168.1.10:8889/
[renderer] Connected, DEVICE_HELLO sent, waiting for CONFIG
[renderer] CONFIG received: 64x32, brightness 128, 30 FPS
[display] 150 frames in 5.0 s, panel refreshed at 157 Hz
```

La dernière ligne se répète toutes les 5 s. Elle distingue les frames reçues du renderer et la fréquence à laquelle
la carte balaie la dalle, qui n'en dépend pas : voir [HARDWARE.md](../docs/HARDWARE.md#fréquence-de-rafraîchissement).

Les premières lignes manquent si le moniteur s'ouvre trop tard. Ni le token ni le mot de passe n'y figurent.

## Pixel de statut

| Couleur | Phase |
|---------|-------|
| Jaune | Connexion au WiFi |
| Bleu | Connexion au renderer |
| Violet | `DEVICE_HELLO` envoyé, `CONFIG` attendu |
| Vert | Affichage |
| Orange | WiFi ou renderer injoignable ou perdu, nouvel essai prévu |
| Rouge | Erreur du renderer ou message invalide, nouvel essai prévu |
| Rouge clignotant | Arrêt : la raison est répétée dans le journal |

## Reconnexion

Les délais sont de 1, 2, 4, 8, 16 puis 24 s, allongés d'une part aléatoire d'un quart au plus, donc 30 s au
maximum. Ils repartent de 1 s après 10 s d'affichage continu. La dernière image reste affichée.

Un token refusé ou révoqué (`ERROR 0x04` ou `0x09`) arrête les essais : le pixel clignote en rouge. Mettre dans
`settings.h` le token actuel du device, puis flasher, ou appuyer sur RESET si le token était bon. Les autres erreurs
donnent lieu à un nouvel essai.

Trois limites sont propres au firmware, la spec ne les fixe pas : 15 s pour obtenir le WiFi, 10 s pour recevoir
`CONFIG`, et environ 20 s pour constater une coupure que rien n'annonce, par deux pings sans réponse.

## Vérifier sur la dalle

1. **Mire de démarrage**, 3 s au moins et jusqu'à la première frame : trois bandes, rouge, verte et bleue de gauche à
   droite. Les coins sont blanc en haut à gauche, jaune en haut à droite, cyan en bas à gauche, magenta en bas à
   droite.
2. **Scène du renderer** : un F orange qui traverse la dalle, à l'endroit, comme décrit dans
   [son README](../renderer/README.md#ce-que-la-scène-doit-montrer). Elle est affichée à la luminosité de `CONFIG`,
   celle du device dans le dashboard. Le dégradé du fond, très sombre, n'a plus que deux niveaux par couleur sur la
   dalle : il apparaît en quatre blocs, noir, rouge, bleu et violet. Voir [HARDWARE.md](../docs/HARDWARE.md#perte-de-couleur).
3. **Perte du renderer** : l'arrêter par `Ctrl+C`. L'image se fige, le pixel passe à l'orange et les délais
   s'allongent dans le journal. Le relancer : l'affichage reprend sans RESET.
4. **Perte du WiFi** : couper le point d'accès, puis le rétablir. Même résultat.

## Tester

```bash
pio test -e native                  # sur l'ordinateur, sans carte
pio test -e native -f test_codec    # une seule suite
```

## Code

| Dossier | Contenu |
|---------|---------|
| `lib/device_core` | Codec, session, couleurs, mire et délais, sans Arduino. Testé contre les [vecteurs partagés](../protocol/vectors/README.md) |
| `src` | L'adaptateur : WiFi, WebSocket, dalle, pixel de statut, journal |
| `include` | La configuration locale et son exemple |
| `test` | Les tests, exécutés sur l'ordinateur |

Le choix des bibliothèques est dans [HARDWARE.md](../docs/HARDWARE.md#bibliothèques-du-firmware).
