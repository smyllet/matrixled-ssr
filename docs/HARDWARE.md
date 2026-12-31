# Matériel

> **Règle de ce document** : toute valeur est soit **sourcée** (documentation constructeur, ou code du firmware
> V1 qui a réellement fonctionné), soit explicitement marquée **à vérifier**. Rien n'est écrit de mémoire.
>
> Les versions antérieures de ce document contenaient plusieurs valeurs fausses, dont un brochage qui n'aurait
> pas fonctionné. Le détail figure en fin de document.

## Matériel de référence

**Adafruit MatrixPortal S3** pilotant une dalle **HUB75**, via **Adafruit Protomatter**.

C'est le seul matériel pour lequel un firmware a réellement tourné sur ce projet, et la seule technologie
supportée ([ADR-0005](adr/0005-hub75-dabord.md)).

### Caractéristiques

| Caractéristique | Valeur | Source |
|-----------------|--------|--------|
| Microcontrôleur | ESP32-S3 | Adafruit |
| Flash | 8 Mo | Adafruit |
| **PSRAM** | **2 Mo** | Adafruit |
| WiFi | 2,4 GHz uniquement | ESP32-S3, monobande |
| Connecteur dalle | HUB75, 2×8 broches | Adafruit |
| NeoPixel de statut | **GPIO 4** | Adafruit + firmware V1 |
| Bouton Up | GPIO 6 | Adafruit |
| Bouton Down | GPIO 7 | Adafruit |
| Capteur embarqué | Accéléromètre **LIS3DH** | Adafruit |

Deux points méritent attention car ils contredisent la documentation précédente :

- **2 Mo de PSRAM**, pas 8. Cela reste très confortable — une frame 64×32 occupe 6 Ko — mais l'ordre de grandeur
  compte pour les grandes dalles ([PERFORMANCE.md](PERFORMANCE.md)).
- Le seul capteur embarqué est un **accéléromètre**. Il n'y a pas de capteur de luminosité, donc pas de réglage
  automatique de la luminosité sans composant additionnel.

## Brochage HUB75

Valeurs issues du **firmware V1**, qui a effectivement piloté une dalle. C'est la source la plus fiable
disponible : du code qui a tourné prime sur une table recopiée.

```c
// Adafruit MatrixPortal S3 — Adafruit_Protomatter
uint8_t rgbPins[]  = {42, 41, 40, 38, 39, 37};   // R1 G1 B1 R2 G2 B2
uint8_t addrPins[] = {45, 36, 48, 35, 21};       // A B C D E
uint8_t clockPin   = 2;
uint8_t latchPin   = 47;
uint8_t oePin      = 14;

uint8_t rgbCount   = 1;
uint8_t addrCount  = 4;   // 4 lignes d'adresse pour une dalle 64×32
uint8_t bitDepth   = 6;

Adafruit_Protomatter matrix(
    WIDTH, bitDepth, rgbCount, rgbPins,
    addrCount, addrPins, clockPin, latchPin, oePin, false);
```

`addrCount` dépend de la hauteur de la dalle : 4 lignes d'adresse pour une 64×32, 5 pour une 64×64. La cinquième
broche d'adresse (E) passe par un cavalier sur la carte — **à vérifier** sur la carte utilisée, la documentation
Adafruit indiquant qu'il peut être relié à la broche 8 ou 16 du connecteur HUB75.

Le dernier paramètre active le double tampon. Le firmware actuel le met à `true` : une frame n'apparaît qu'une
fois entière.

Le firmware actuel remplace aussi `bitDepth = 6` par 5.

### Fréquence de rafraîchissement

Protomatter recompose l'image par modulation temporelle : chaque bit de couleur supplémentaire double à peu près la
durée d'un balayage. Mesuré le 29 décembre 2026 sur la MatrixPortal S3 et une dalle 64×32 en balayage 1/16, pendant la
réception de 30 FPS en WiFi :

| `bitDepth` | Rafraîchissement | Frames reçues | À l'œil |
|------------|------------------|---------------|---------|
| 6 | 83 à 84 Hz | 30 par seconde | Balayage visible, ligne par ligne |
| **5** (retenu) | 157 à 158 Hz | 30 par seconde | Balayage moins visible, mais encore perceptible |

Les fréquences viennent du journal série, par relevés de 5 s, la carte étant branchée au PC et la dalle non alimentée :
c'est la carte qui rythme le balayage. L'observation à l'œil a été faite ensuite, dalle alimentée.

Passer de 6 à 5 bits ne retire que des nuances de vert, le canevas n'ayant que 5 bits pour le rouge et le bleu
([Perte de couleur](#perte-de-couleur)).

**Limite connue** : le balayage reste légèrement visible à 5 bits. Descendre à 4 bits retirerait la moitié des niveaux
de chaque couleur, et n'a pas été essayé.

## Alimentation

| Élément | Valeur | Source |
|---------|--------|--------|
| Dalle 64×32, mesuré en usage | ~3,4 A à 5 V | Adafruit |
| Dalle 64×32, pire cas | ~4 A à 5 V | Adafruit |
| Alimentation recommandée, une dalle 64×32 | **5 V 4 A** | Adafruit |
| Tension | 5 V, **jamais plus** | Adafruit |

Le pire cas théorique — tous les pixels en blanc, pleine luminosité — donne un chiffre plus élevé, mais Adafruit
relève environ 3,4 A en pratique sur une 64×32 et recommande 4 A.

**Ordres de grandeur pour d'autres géométries** — extrapolés au prorata des pixels, donc **à vérifier** :

| Géométrie | Alimentation indicative |
|-----------|-------------------------|
| 32×32 | 5 V 2 A |
| 64×32 | 5 V 4 A *(sourcé)* |
| 64×64 | 5 V 8 A |
| 128×64 | 5 V 16 A |

### Branchement

| Élément | Alimentation |
|---------|--------------|
| Carte | USB-C du PC : alimentation, flash et journal série |
| Dalle | Sa propre alimentation 5 V 4 A, sur son connecteur d'alimentation |

La masse commune passe par le connecteur HUB75.

C'est le montage de développement. La carte y verra un ordinateur et gardera la dalle noire une fois
[#111](https://github.com/smyllet/matrixled-ssr/issues/111) livré : il faudra alors compiler l'environnement
`matrixportal_s3_panel_on` pour voir l'image ([Brancher un ordinateur](#brancher-un-ordinateur)).

**Ne pas relier la borne à vis 5V de la carte à la dalle quand celle-ci a sa propre alimentation.** Cette borne est
une **sortie**, reliée directement au 5 V de l'USB : le fil rouge entre la carte et la dalle mettrait les deux
alimentations en parallèle, au risque d'endommager le matériel. Adafruit déconseille d'alimenter la carte par
ces bornes, et recommande de ne pas s'en servir du tout quand la dalle a son alimentation.

### Précautions

- Ne jamais alimenter une dalle depuis le port USB d'un ordinateur : la limite est de 500 mA à 1 A selon le port,
  très en dessous du besoin.
- Utiliser des conducteurs de section suffisante — AWG 18 ou plus gros au-delà de 5 A.
- Alimenter la dalle et la carte depuis la même masse.

### Brancher un ordinateur

La configuration ([PROTOCOL-USB.md](PROTOCOL-USB.md)) et le flash se font par le port USB-C de la carte. **Quand la carte
alimente aussi la dalle, couper d'abord le fil 5 V de la dalle**, par un interrupteur si elle est dans un boîtier : le port d'un
ordinateur ne peut pas la fournir.

La carte ne peut pas couper ce fil elle-même. Lu dans le schéma d'Adafruit :

- le 5 V de l'USB va directement à la borne de la dalle, sans fusible ni interrupteur commandé ;
- les broches CC de l'USB-C, par lesquelles un chargeur annonce son courant, vont seulement à des résistances de 5,1 kΩ. Le
  firmware ne peut donc pas connaître la puissance du chargeur.

En cas d'oubli, le firmware garde la dalle **noire** dès qu'il détecte un ordinateur, jusqu'au redémarrage
([ADR-0035](adr/0035-dalle-noire-sur-un-ordinateur.md), pas encore implémenté :
[#111](https://github.com/smyllet/matrixled-ssr/issues/111)) :

| Au bout du câble | Dalle |
|------------------|-------|
| Ordinateur allumé | Noire |
| Chargeur | Allumée |
| Ordinateur éteint dont le port reste alimenté, ou câble sans fils de données | Allumée : la carte croit voir un chargeur |

La détection prend une à deux secondes au démarrage, valeur **à vérifier** sur la carte. Elle n'agit ni pendant un flash, ni en
mode bootloader. La consommation d'une dalle noire n'a pas été mesurée.

## Réseau

| Caractéristique | Valeur |
|-----------------|--------|
| Bande | 2,4 GHz uniquement — l'ESP32-S3 ne fait pas de 5 GHz |
| Norme | 802.11 b/g/n |

Le point d'attention n'est pas le débit d'une dalle (1,48 Mbit/s en 64×32, voir
[PERFORMANCE.md](PERFORMANCE.md)) mais la contention : plusieurs dalles en flux permanent partagent le même
canal 2,4 GHz que le reste du réseau.

Réglages recommandés côté firmware : `WIFI_PS_NONE` pour supprimer le jitter de mise en veille, et `TCP_NODELAY`
pour éviter qu'une frame n'attende le remplissage d'un segment.

## Géométries supportées

Le protocole plafonne à **65 536 pixels** par device, soit 256×256, du fait de l'index de pixel sur 16 bits
([PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md)).

En pratique, la limite utile vient bien avant : de la bande passante WiFi et de l'alimentation. Une 128×128
demande 11,8 Mbit/s en flux complet permanent et une alimentation conséquente.

## Bibliothèques du firmware

Les versions, exactes, sont dans [`firmware/platformio.ini`](../firmware/platformio.ini).

| Rôle | Choix | Écarté |
|------|-------|--------|
| Plateforme | `espressif32` 8.0.0 (Arduino 3.3, ESP-IDF 5) | 9.0.0, passée à ESP-IDF 6 : Protomatter 1.7.1 n'y compile pas |
| Dalle | Adafruit Protomatter | ESP32-HUB75-MatrixPanel-DMA : son README déconseille la MatrixPortal S3 quand le WiFi est actif |
| WebSocket | `links2004/WebSockets` | `ArduinoWebsockets` et `esp_websocket_client`, voir plus bas |
| NeoPixel de statut | Adafruit NeoPixel | — |
| Bootstrap | `HTTPClient` et `NetworkClientSecure`, fournis par le framework | — |
| JSON du bootstrap | ArduinoJson | — |

### Perte de couleur

Le canevas de Protomatter est en **RGB565** : 5 bits pour le rouge et le bleu, 6 pour le vert, alors que le protocole
en transporte 8. La luminosité s'applique donc sur les 8 bits, **avant** la réduction. L'inverse perdrait encore des
niveaux. Avec `bitDepth = 5`, la dalle n'affiche aussi que 5 bits de vert. Une luminosité basse réduit encore le
nombre de teintes visibles : à 128, un canal n'a plus que 17 niveaux.

### Client WebSocket

`links2004/WebSockets` est maintenu, accepte les messages jusqu'à 15 Ko, active `TCP_NODELAY` et répond seul aux
pings. Lu dans ses sources (2.7.3), il a trois limites :

- `loop()` rend la main s'il n'y a rien à lire, mais attend la fin d'un message commencé, 5 s au plus. La connexion
  TCP bloque aussi, 5 s au plus. La dalle reste affichée pendant ce temps ;
- il ne réassemble pas les messages fragmentés. Le firmware ferme alors la connexion ;
- il fait une allocation par message reçu.

Écartés :

- **`gilmaimon/ArduinoWebsockets`**, celui de la V1 : plus aucune version depuis juin 2024, et la charge utile est
  copiée octet par octet dans une `String` ;
- **`esp_websocket_client`** d'Espressif : maintenu, mais absent du framework Arduino précompilé. Il faudrait
  construire aussi ESP-IDF, et réassembler les frames, qu'il livre par morceaux.

### TLS

Les autorités de Mozilla sont embarquées dans le framework, environ 66 Ko de flash
([ADR-0028](adr/0028-verification-tls-du-firmware.md)). Lu dans ses sources et dans celles de `links2004/WebSockets` :

- `links2004/WebSockets` accepte **tout certificat**, sans le dire, si on ne lui donne ni autorité ni bundle. Le firmware
  lui passe donc l'adresse et la taille du bundle. Elle les garde, et les redonne à chaque connexion qu'elle ouvre ;
- les dates des certificats ne sont pas vérifiées : `CONFIG_MBEDTLS_HAVE_TIME_DATE` est désactivé dans le framework
  précompilé ;
- les tampons d'une connexion TLS vont en RAM interne, au moins 32 Ko. Le firmware ferme donc la connexion à la plateforme
  avant d'ouvrir celle du renderer ;
- la négociation TLS est limitée à 10 s vers la plateforme, mais à **120 s** vers le renderer : `links2004/WebSockets` ne
  permet pas de changer cette valeur. Un serveur muet peut donc bloquer le firmware pendant ce temps. La dalle reste
  affichée.

## Bibliothèques du firmware V1

Références utiles, telles qu'employées dans le `platformio.ini` V1 :

```ini
board = adafruit_matrixportal_esp32s3
framework = arduino

lib_deps =
    adafruit/Adafruit Protomatter@^1.7.0    ; pilotage HUB75
    adafruit/Adafruit NeoPixel@^1.12.0      ; NeoPixel de statut (GPIO 4)
    gilmaimon/ArduinoWebsockets@^0.5.4      ; client WebSocket
```

`AnimatedGIF`, présent en V1, n'est plus nécessaire : le décodage GIF relevait de l'approche par clip pré-rendu
([ADR-0001](adr/0001-streaming-de-frames.md)). `ArduinoJson` ne sert plus qu'au bootstrap : les messages échangés avec
le renderer sont binaires.

> **Note sur l'authentification.** Le firmware V1 utilisait `client.addHeader("token", …)`. Cette approche n'est
> plus retenue : l'authentification se fait désormais par premier message binaire, pour rester implémentable
> depuis un navigateur ([ADR-0011](adr/0011-auth-premier-message.md)).

## Corrections apportées à ce document

Les valeurs suivantes figuraient dans la version précédente et étaient fausses :

| Affirmation précédente | Réalité | Impact |
|------------------------|---------|--------|
| Brochage CLK 41, OE 38, LAT 40, A 39, B 42, C 45, D 48 | Voir ci-dessus | **N'aurait pas fonctionné** |
| 8 Mo de PSRAM | 2 Mo | Dimensionnement des tampons |
| Capteur de luminosité BH1750 | Accéléromètre LIS3DH, pas de capteur de luminosité | Fonctionnalité inexistante |
| LED rouge GPIO 47, verte GPIO 48 | Un NeoPixel unique sur GPIO 4 | Diagnostic |
| Boutons A et B sur GPIO 0 et 1 | Up sur 6, Down sur 7 | — |
| 64×32 : 10 à 15 A, alimentation 5 V 20 A | ~3,4 A, alimentation 5 V 4 A | Surdimensionnement d'un facteur 5 |
| 64×64 : alimentation 5 V 40 A | Ordre de grandeur : 5 V 8 A | idem |

Les valeurs de consommation précédentes mélangeaient les ordres de grandeur des rubans adressables et des dalles
HUB75 — deux technologies dont la documentation promettait à tort le support simultané
([ADR-0005](adr/0005-hub75-dabord.md)).

## Sources

- [Adafruit MatrixPortal S3 — Overview](https://learn.adafruit.com/adafruit-matrixportal-s3/overview)
- [Adafruit MatrixPortal S3 — Pinouts](https://learn.adafruit.com/adafruit-matrixportal-s3/pinouts)
- [Adafruit MatrixPortal S3 — USB Power](https://learn.adafruit.com/adafruit-matrixportal-s3/usb-power)
- [RGB LED Matrix Basics — Power](https://learn.adafruit.com/32x16-32x32-rgb-led-matrix/powering)
- [Adafruit MatrixPortal S3 — schéma](https://github.com/adafruit/Adafruit-MatrixPortal-S3-PCB)
- Firmware V1 du projet : `git show c502659^:firmware/src/main.cpp`
