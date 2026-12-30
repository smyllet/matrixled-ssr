# Firmware

Demande à la plateforme l'adresse de son renderer, reçoit ses frames par le
[protocole device](../docs/PROTOCOL-DEVICE.md) et les affiche sur une dalle HUB75.

Il est **partiel** : une dalle 64×32 sur une Adafruit MatrixPortal S3, le WiFi, l'adresse de la plateforme et le token
étant compilés dans le firmware. Il affiche les `FULL_FRAME` et les `DELTA_FRAME`, en `ws://` ou `wss://` : ni
`STATUS_UPDATE`, ni mise à jour à distance.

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

Remplir `settings.h`, que git ignore : le WiFi, en 2,4 GHz uniquement, l'adresse de la plateforme et ce token. Ces
valeurs se retrouvent en clair dans le firmware compilé : ne pas le partager.

`PLATFORM_URL` est l'adresse du dashboard, en `http://` ou `https://`, sans `/api`. En développement, c'est
`http://<IP du PC>:3000`, le dashboard étant ouvert au réseau local :

```bash
cd ../webapp
pnpm dev:lan
```

En `https://`, et en `wss://` vers le renderer, le certificat doit venir d'une autorité reconnue. Un certificat auto-signé
est refusé, mais un certificat expiré est accepté : voir
[ADR-0028](../docs/adr/0028-verification-tls-du-firmware.md).

Lancer le renderer sur le PC, relié à la plateforme et ouvert au réseau local. `RENDERER_ENDPOINTS` porte l'adresse du
PC, `RENDERER_TOKEN` le token du renderer, décrit dans [son README](../renderer/README.md#lancer) :

```bash
cd ../renderer
RENDERER_LISTEN_ADDR=0.0.0.0:8889 RENDERER_ENDPOINTS=ws://192.168.1.10:8889/ \
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_… go run ./cmd/renderer
```

Le pare-feu du PC doit accepter les ports TCP 3000 et 8889. L'adresse du renderer n'est pas à donner au firmware : la
plateforme lui transmet `RENDERER_ENDPOINTS`.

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
[platform] Asking http://192.168.1.10:3000/api/v1/device/bootstrap
[platform] Renderer address received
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
| Cyan | Demande de l'adresse du renderer à la plateforme |
| Bleu | Connexion au renderer |
| Violet | `DEVICE_HELLO` envoyé, `CONFIG` attendu |
| Vert | Affichage |
| Orange | WiFi, plateforme ou renderer injoignable ou perdu, ou aucune adresse de renderer : nouvel essai prévu |
| Rouge | Erreur du renderer, token refusé par lui compris, message invalide, ou device déclaré avec une autre taille de dalle : nouvel essai prévu |
| Rouge clignotant | Arrêt, par exemple sur un token refusé par la plateforme : la raison est répétée dans le journal |

## Démarrage sans la plateforme

Le firmware garde en flash la dernière réponse de la plateforme. Si elle est injoignable au démarrage, il se connecte aux
adresses de cette réponse. S'il n'en a pas, la mire reste affichée et il redemande sans fin.

Cette réponse est ignorée après un flash avec un autre token ou une autre plateforme, et effacée si la plateforme refuse
le token. Tous les cas sont dans [PROTOCOL-DEVICE.md](../docs/PROTOCOL-DEVICE.md#bootstrap).

## Reconnexion

Quand la plateforme donne plusieurs adresses, le firmware les essaie dans l'ordre, sans attendre entre elles. Les délais
ci-dessous s'appliquent une fois toutes les adresses essayées.

Les délais sont de 1, 2, 4, 8, 16 puis 24 s, allongés d'une part aléatoire d'un quart au plus, donc 30 s au
maximum. Ils repartent de 1 s après 10 s d'affichage continu. La dernière image reste affichée.

Le firmware redemande l'adresse de son renderer à la plateforme dans deux cas, et le journal dit lequel :

- le renderer a refusé le token (`ERROR 0x04` ou `0x09`), par exemple après une réassignation :
  `Asking again: the renderer refused the token of the device` ;
- 5 tentatives d'affilée ont échoué, le WiFi étant connecté : `Asking again: 5 failed attempts in a row`.

Si la plateforme est injoignable, il essaie la dernière adresse connue. Les règles complètes sont dans
[PROTOCOL-DEVICE.md](../docs/PROTOCOL-DEVICE.md#reconnexion).

Seul un token refusé par la plateforme (`401`) arrête les essais : le pixel clignote en rouge. Mettre dans `settings.h`
le token actuel du device, puis flasher, ou appuyer sur RESET si le token était bon.

Ces limites sont propres au firmware, la spec ne les fixe pas :

- 15 s pour obtenir le WiFi ;
- 5 s pour joindre la plateforme, 10 s pour négocier TLS avec elle, 5 s sans rien recevoir et 10 s pour toute sa réponse,
  de 4 Ko au plus ;
- 10 s pour recevoir `CONFIG` ;
- environ 20 s pour constater une coupure que rien n'annonce, par deux pings sans réponse.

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
5. **Démarrage sans la plateforme** : après un démarrage normal, arrêter `pnpm dev:lan`, laisser le renderer tourner et
   appuyer sur RESET. Le journal indique `Using the last known address` et la scène s'affiche.
6. **Réassignation, device connecté** : relancer la plateforme et assigner le device à un autre renderer lancé, dans le
   dashboard. Le journal montre le refus `0x09`, `Asking again` puis la nouvelle adresse, et la scène revient sans
   RESET.
7. **Réassignation, device hors ligne** : couper le point d'accès, réassigner le device, puis rétablir le WiFi. Même
   résultat, avec un refus `0x04`.
8. **Plateforme injoignable** : arrêter `pnpm dev:lan` juste après avoir réassigné le device hors ligne, puis rétablir
   le WiFi. Le journal alterne `Asking again` et le refus de l'ancien renderer, avec des délais qui s'allongent.
   Relancer la plateforme : la scène revient.
9. **Changement d'adresse du renderer** : le relancer sur un autre port, dans `RENDERER_LISTEN_ADDR` et
   `RENDERER_ENDPOINTS`. Après 5 échecs, le journal montre la nouvelle adresse et la scène revient.
10. **Token régénéré** : régénérer le token du device dans le dashboard. Le journal montre le refus `0x09`,
    `Asking again`, puis l'arrêt, et le pixel clignote en rouge. Flasher le nouveau token pour repartir.

## Tester

```bash
pio test -e native                  # sur l'ordinateur, sans carte
pio test -e native -f test_codec    # une seule suite
```

## Code

| Dossier | Contenu |
|---------|---------|
| `lib/device_core` | Adresses, réponse de la plateforme, son cache et quand la redemander, codec, session, couleurs, mire et délais, sans Arduino. Codec testé contre les [vecteurs partagés](../protocol/vectors/README.md) |
| `src/main.cpp` | L'adaptateur : WiFi, dalle, pixel de statut, journal, enchaînement des phases |
| `src/platform_client` | La requête HTTP à la plateforme |
| `src/cache_store` | Le cache, en flash |
| `src/renderer_socket` | Le WebSocket vers le renderer, et sa vérification TLS |
| `include` | La configuration locale et son exemple |
| `test` | Les tests, exécutés sur l'ordinateur |

Le choix des bibliothèques est dans [HARDWARE.md](../docs/HARDWARE.md#bibliothèques-du-firmware).
