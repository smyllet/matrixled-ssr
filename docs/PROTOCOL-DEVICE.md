# Protocole device

> **Version du protocole** : 1
> **Statut** : spécification de référence
> Décisions : [ADR-0003](adr/0003-websocket-binaire-tcp.md) (WebSocket/TCP),
> [ADR-0011](adr/0011-auth-premier-message.md) (authentification),
> [ADR-0009](adr/0009-bootstrap-par-redirection.md) (bootstrap).

Ce document spécifie les échanges entre un **renderer** et un **device**. Il est écrit pour être implémentable
sans autre référence — par un firmware ESP32 comme par une page web ([SIMULATOR.md](SIMULATOR.md)).

## Principes

1. **Binaire, sans exception.** Aucun JSON sur ce chemin : le coût de parsing est payé trente fois par seconde
   sur un microcontrôleur. Les notions de zone et de layout n'apparaissent pas ici — elles sont internes au
   renderer et ne sont jamais transmises.
2. **Little-endian pour toutes les valeurs multi-octets**, sans exception. C'est l'ordre natif de l'ESP32 et du
   x86 : un `memcpy` suffit des deux côtés.
3. **Taille déductible du header.** Aucun message n'exige de scanner son contenu pour connaître sa longueur.
4. **Le device ne décide rien.** Il reçoit, décode, écrit. Aucune logique d'affichage embarquée.

### Notation

`u8`, `u16`, `u32` : entiers non signés, little-endian. `i16` : entier **signé**, little-endian.
`f32` : IEEE 754 simple précision, little-endian. Les offsets sont en octets, à partir de 0.

---

## Bootstrap

Sur une carte, l'adresse de la plateforme et le token viennent des réglages enregistrés en flash
([PROTOCOL-USB.md](PROTOCOL-USB.md)). Le simulateur a les siens par le dashboard ([SIMULATOR.md](SIMULATOR.md)).

Avant sa première connexion WebSocket, le device demande à la plateforme l'adresse de son renderer. Il la redemande
quand son renderer le refuse ou reste introuvable : [Reconnexion](#reconnexion) dit quand.

```http
GET /api/v1/device/bootstrap
Authorization: Bearer <token device>
```

```jsonc
{
  "data": {
    "renderer_urls": ["wss://renderer.example.net:8889", "ws://192.168.1.50:8889"],
    "panel": { "width": 64, "height": 32, "chain": 1 },
    "scene_version": 42
  }
}
```

Comme toute réponse de l'API, le contenu est enveloppé dans la clé `data`. Le device lit donc
`data.renderer_urls`, pas `renderer_urls` à la racine.

`renderer_urls` est la liste déclarée par le renderer, transmise telle quelle. **Le client choisit** : un
firmware retient `wss://` s'il est présent et `ws://` sinon ; le simulateur ne retient que ce que le navigateur
autorise depuis l'origine de la page qui le sert
([ADR-0016](adr/0016-transports-declares-par-le-renderer.md)).

Le device essaie les adresses qu'il retient dans l'ordre de la liste, et passe à la suivante quand la connexion ne
s'ouvre pas. Il n'attend, selon le [retrait habituel](#reconnexion), qu'une fois la liste épuisée.

Un firmware ne se rabat jamais de `wss://` sur `ws://` : dès qu'une adresse `wss://` figure dans la liste, il n'essaie
que celles-là, même si elles échouent. Il vérifie le certificat du renderer et celui de la plateforme
([ADR-0028](adr/0028-verification-tls-du-firmware.md)).

Le device **met cette réponse en cache localement** et repart dessus si la plateforme ne répond pas à un
appel suivant, au démarrage ou non. Sans ce cache, une panne de la plateforme empêcherait tout redémarrage, ce qui
contredirait l'autonomie garantie par [ADR-0008](adr/0008-renderer-autonome.md).

Une carte arrêtée par un `401` reste configurable par USB, et repart avec les réglages qu'il reçoit.

C'est le seul échange HTTP du cycle de vie d'un device, et son seul échange en JSON par le réseau.

Ce que fait un firmware selon la réponse, au démarrage comme ensuite :

| Réponse | Connexion | Cache |
|---------|-----------|-------|
| `200` avec une adresse utilisable et la bonne dalle | Aux adresses reçues | Remplacé, sauf s'il est identique |
| `200`, `renderer_urls` vide ou sans adresse utilisable | Aucune, nouvel appel après le retrait | Gardé, pas employé |
| `200`, `panel` différent de la dalle du firmware | Aucune, nouvel appel après le retrait | Gardé, pas employé |
| `401` | Aucune, le device s'arrête et le signale : c'est le seul refus qui l'arrête | Effacé |
| Tout le reste : pas de réponse, délai dépassé, autre statut, corps invalide ou trop gros | Aux adresses en cache ; sans cache, nouvel appel après le retrait | Gardé |

- **La plateforme fait foi.** Quand elle a répondu sans adresse utilisable, ou avec une autre dalle, le device ne se
  connecte plus à l'ancienne adresse, même si elle devient injoignable. Il n'emploie de nouveau son cache qu'après une
  réponse utilisable ou un redémarrage.
- **Une redirection n'est pas suivie** : elle enverrait le token ailleurs. Elle compte comme une panne.
- **Le cache est lié au token, à l'adresse de la plateforme et à la dalle.** Si l'un change, il est ignoré, comme un cache
  corrompu ou d'un autre format. Il ne contient pas le token.
- **`panel` se compare sur `width` et `height`**, la taille totale en pixels, dont dépendent les frames. `chain` compte les
  dalles qui forment cette surface : il ne change pas la taille des frames, et le firmware ne le compare pas.

Précisions :

- `renderer_urls` est **vide** tant que le renderer assigné n'a déclaré aucun transport sur le plan de contrôle.
  Le device n'a alors nulle part où se connecter : il réessaie plus tard, sans employer son cache.
- `scene_version` vaut `null` si aucune scène n'est assignée — un écran noir, pas une erreur.
- Tout refus d'authentification répond `401` avec le même corps, que le token soit absent, malformé, d'une autre
  portée (`mxr_…`), d'un préfixe inconnu ou d'un secret faux : la réponse ne dit pas si le device existe.

---

## Séquence de connexion

```
Device                                              Renderer
  │                                                     │
  │  ── ouverture WebSocket (aucun credential) ────────▶│
  │                                                     │  démarre le délai
  │                                                     │  d'authentification
  │  ── 0x01 DEVICE_HELLO (token, version, géométrie) ─▶│
  │                                                     │  valide l'empreinte
  │                                                     │  vérifie la géométrie
  │◀─ 0x02 CONFIG (géométrie autoritaire, fps) ─────────│
  │                                                     │
  │◀─ 0x03 FULL_FRAME (obligatoire en premier) ─────────│
  │◀─ 0x04 DELTA_FRAME ─────────────────────────────────│
  │◀─ 0x04 DELTA_FRAME ─────────────────────────────────│
  │  ── 0x05 STATUS_UPDATE (périodique) ───────────────▶│
  │                                                     │
```

**En cas d'échec**, le renderer envoie un `0x06 ERROR` puis ferme la connexion. Il ne laisse jamais une
connexion non authentifiée ouverte.

Le code de fermeture WebSocket est `1008` après un `ERROR`, et `1001` quand le renderer s'arrête, sans `ERROR`. Le
motif qui fait foi est celui de l'`ERROR`.

Après l'authentification, le renderer n'accepte que `STATUS_UPDATE` et `ERROR`, et refuse tout autre message avec
`ERROR 0x01`.

Un message de plus de 1 024 octets est refusé avec `ERROR 0x01` à tout moment, avant tout autre contrôle. Aucune
version de `DEVICE_HELLO` ne peut donc dépasser cette taille.

Un renderer qui n'a aucun registre, ni reçu ni relu de son disque, répond `503` à l'ouverture. Il ne connaît aucun
device, et un `ERROR 0x04` ferait passer pour refusés ceux qui sont valides : le device réessaie, comme pour un renderer
injoignable.

### Authentification

La connexion s'ouvre **sans credential** : l'API WebSocket des navigateurs ne permet pas de définir d'en-tête
HTTP, et le simulateur doit parler exactement le même protocole que le matériel
([ADR-0011](adr/0011-auth-premier-message.md)).

Le device envoie donc son token dans le premier message binaire. Le renderer :

- démarre un **délai d'authentification de 5 secondes** à l'ouverture de la socket ;
- ferme la connexion avec `ERROR 0x05` si aucun message n'est arrivé dans ce délai ;
- ferme aussitôt avec `ERROR 0x01` si le premier message n'est pas un `DEVICE_HELLO` bien formé ;
- ferme avec `ERROR 0x04` si l'empreinte du token ne correspond à aucun device qui lui est assigné.

Le renderer ne détient que des **empreintes** de tokens, jamais les tokens en clair
([DATA-MODEL.md](DATA-MODEL.md#credentials)).

### Négociation de version

`DEVICE_HELLO` porte `protocol_version`. Le renderer refuse avec `ERROR 0x06` toute version majeure qu'il ne
sait pas parler. La version retenue est renvoyée dans `CONFIG`.

La version se contrôle **avant la taille attendue** : une autre version peut avoir une autre disposition, et doit être
refusée comme telle plutôt que comme un message malformé.

### Contrôle de géométrie

`DEVICE_HELLO` déclare la géométrie que le device croit avoir ; `CONFIG` renvoie celle qui **fait autorité**,
issue du registre. En cas de divergence, le renderer envoie `ERROR 0x03` et ferme : afficher une frame calculée
pour une autre géométrie produirait une image corrompue et, si la frame est plus grande que le tampon, un
débordement.

### Une seule connexion active par device

Si un device déjà connecté ouvre une seconde connexion, **la nouvelle remplace l'ancienne** : le renderer envoie
`ERROR 0x08` sur la précédente et la ferme.

Cette règle est nécessaire indépendamment du simulateur : après une coupure WiFi, l'ancienne socket reste
souvent ouverte côté renderer, et sans cette règle le device se retrouverait incapable de se reconnecter jusqu'à
expiration du keep-alive TCP.

### Expiration du bail

Le droit de recevoir des frames est un **bail**, borné par l'`offlineGrace` du device
([ADR-0015](adr/0015-bail-de-session-device.md)). Quand le renderer est resté sans contact avec la plateforme
plus longtemps que cette durée, il ferme la connexion avec `ERROR 0x0A`, **y compris une connexion établie de
longue date**. Les reconnexions sont ensuite refusées avec le même code tant que le contact n'est pas rétabli.
Le token est vérifié d'abord : un token faux reçoit `ERROR 0x04`, bail expiré ou non. Ce qui compte comme contact est défini
par le [protocole de contrôle](PROTOCOL-CONTROL.md#le-contact-et-le-bail).

`0x0A` n'est ni `0x04` ni `0x09` : le token reste valide, c'est le renderer qui n'est plus en mesure de
l'affirmer. Ce code ne fait donc pas rappeler le bootstrap à lui seul ; reçu avant `CONFIG`, il compte comme un échec.
L'état est transitoire et se résout dès que la plateforme redevient joignable. Le device réessaie donc avec un
retrait exponentiel plafonné, sans considérer son credential comme perdu.

---

## Messages

**Les codes suivent l'ordre de la session** : poignée de main, configuration, données, télémétrie, erreur.
C'est l'ordre dans lequel ce document les décrit, et celui dans lequel une trace les fait apparaître.

| Code | Nom | Sens | Taille |
|------|-----|------|--------|
| `0x01` | `DEVICE_HELLO` | Device → Renderer | 11 + N |
| `0x02` | `CONFIG` | Renderer → Device | 10 |
| `0x03` | `FULL_FRAME` | Renderer → Device | 9 + w×h×3 |
| `0x04` | `DELTA_FRAME` | Renderer → Device | 7 + 5×N |
| `0x05` | `STATUS_UPDATE` | Device → Renderer | 27 |
| `0x06` | `ERROR` | Bidirectionnel | 4 + M |

`0x00` n'est le code d'aucun message et ne doit jamais en devenir un : un octet nul est ce qu'on lit d'un tampon
mal initialisé ou d'une frame tronquée, et c'est la seule valeur dont l'invalidité distingue un bug d'un message.

**Les codes d'erreur forment un espace de nommage distinct.** Le `0x06` de cette table est le message `ERROR` ;
le `0x06` de la table des codes d'erreur est « version de protocole non supportée ». Rien ne les relie, et une
implémentation qui les confondrait n'échouerait pas bruyamment.

### 0x01 — DEVICE_HELLO

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x01` |
| 1 | 1 | u8 | `protocol_version` (= 1) |
| 2 | 2 | u16 | `firmware_version` (majeure × 256 + mineure) |
| 4 | 2 | u16 | `declared_width` |
| 6 | 2 | u16 | `declared_height` |
| 8 | 1 | u8 | `panel_type` — `0x00` = HUB75 |
| 9 | 1 | u8 | `flags` — bit 0 : device simulé |
| 10 | 1 | u8 | `token_len` (N) |
| 11 | N | u8[] | `token`, ASCII, **sans terminateur** |

**Total = 11 + N**

### 0x02 — CONFIG

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x02` |
| 1 | 1 | u8 | `protocol_version` retenue |
| 2 | 2 | u16 | `width` faisant autorité |
| 4 | 2 | u16 | `height` faisant autorité |
| 6 | 1 | u8 | `brightness` (0–255) |
| 7 | 1 | u8 | `target_fps` — cadence **effective** de ce device, 1 à 60 ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)) |
| 8 | 2 | u16 | `status_interval_s` — période des `STATUS_UPDATE` |

**Total = 10 octets**

La cadence transmise ici est celle de la scène, éventuellement divisée par le plafond du device. Le calcul est
fait par le renderer ([PROTOCOL-CONTROL.md](PROTOCOL-CONTROL.md#syncfull)) : le device reçoit un seul chiffre et n'arbitre rien.

`CONFIG` peut être renvoyé à tout moment pour modifier luminosité ou cadence sans rouvrir la connexion. Un
changement de géométrie, lui, impose une reconnexion.

### 0x03 — FULL_FRAME

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x03` |
| 1 | 4 | u32 | `sequence` |
| 5 | 2 | u16 | `width` |
| 7 | 2 | u16 | `height` |
| 9 | w×h×3 | u8[] | RGB888, **row-major** |

**Total = 9 + (width × height × 3)** — soit 6 153 octets en 64×32.

Ordre des pixels : ligne par ligne, de gauche à droite et de haut en bas. `index = y × width + x`.

Le device **doit** rejeter la frame si `width` ou `height` diffèrent de sa configuration, ou si la taille du
message ne correspond pas à la formule. C'est la dernière barrière contre un débordement de tampon.

### 0x04 — DELTA_FRAME

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x04` |
| 1 | 4 | u32 | `sequence` |
| 5 | 2 | u16 | `count` (N) |
| 7 | 5 × N | — | N entrées consécutives |

Chaque entrée fait 5 octets :

| Offset relatif | Taille | Type | Champ |
|----------------|--------|------|-------|
| 0 | 2 | u16 | `index` — **little-endian** |
| 2 | 1 | u8 | R |
| 3 | 1 | u8 | G |
| 4 | 1 | u8 | B |

**Total = 7 + (5 × N)**

L'index sur 16 bits **plafonne une dalle à 65 536 pixels**, soit 256×256. Cette limite est structurelle : la
dépasser impose une version 2 du protocole.

Le device valide le message **en entier avant d'écrire le premier pixel** : une `DELTA_FRAME` refusée ne modifie rien.

- **Taille** : elle doit correspondre à la formule, comme pour tout message.
- **Index hors de la dalle** : si un seul `index` vaut `width × height` ou plus, avec la géométrie de `CONFIG`, tout le
  message est refusé. C'est le contrôle de géométrie de ce message, qui ne porte ni largeur ni hauteur.
- **Avant la première `FULL_FRAME` de la session** : le message est refusé, car l'image qu'il modifie est inconnue.
  Celle d'une session précédente ne compte pas.
- **Index répété** : accepté. Les entrées s'appliquent dans l'ordre du message, la dernière l'emporte. Le renderer n'a
  pas de raison d'en émettre, et le détecter coûterait de la mémoire au device sans rien protéger.
- **`count` nul** : accepté. L'image ne change pas, la frame compte et sa `sequence` est mémorisée. Le renderer n'en
  émet pas ([arbitrage](#arbitrage-full--delta)).

Après un refus, le device ferme la connexion : la reconnexion lui rend une `FULL_FRAME`.

**Aucune frame ne porte la luminosité** : elle n'est transportée que par `CONFIG`, qui en est la seule source.
La faire voyager aussi dans l'en-tête d'une frame imposerait une règle de précédence, et donc un défaut — une
frame calculée avant un changement de luminosité écraserait le réglage frais en arrivant après lui. La
luminosité est un réglage du device, pas un attribut de l'image : une scène qui veut fondre au noir assombrit
ses pixels.

### Le compteur `sequence`

Les deux types de frame portent le même compteur, et il obéit à trois règles :

- **Il appartient à la connexion d'un device**, pas à la scène ni au groupe de rendu. Le renderer l'incrémente de
  1 à chaque frame **réellement envoyée à ce device**, quel que soit son type. Un device plafonné
  ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)) ne voit donc aucun trou : les frames qu'il ne reçoit pas
  ne lui ont jamais été numérotées. Deux devices d'un même groupe ont des compteurs indépendants, et c'est
  nécessaire — un compteur partagé rendrait faux le calcul de latence, qui multiplie un écart de séquence par une
  période de frame.
- **Il repart de 0 à chaque connexion**, sur la `FULL_FRAME` obligatoire qui ouvre la session. Le device n'a donc
  aucun état à conserver d'une session à l'autre, et une reconnexion ne se distingue pas d'un premier démarrage.
- **Il boucle modulo 2³²**, ce qui laisse environ deux ans et demi de session continue à 60 FPS. La comparaison
  avec `last_applied_sequence` doit se faire modulo, sans quoi ce bouclage produirait une latence aberrante une
  fois par éternité.

Le device ne fait rien d'autre que le mémoriser et le renvoyer : ni détection de trou, ni demande de
retransmission. L'ordre et l'intégrité sont garantis par TCP ([ADR-0003](adr/0003-websocket-binaire-tcp.md)), et
une frame perdue serait de toute façon remplacée par la suivante avant d'être utile.

### 0x05 — STATUS_UPDATE

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x05` |
| 1 | 4 | f32 | `fps` mesurées |
| 5 | 4 | u32 | `frames_applied` |
| 9 | 4 | u32 | `last_applied_sequence` |
| 13 | 2 | **i16** | `wifi_rssi` en dBm — **valeur signée** |
| 15 | 4 | u32 | `free_heap` en octets |
| 19 | 4 | u32 | `free_psram` en octets |
| 23 | 4 | u32 | `uptime_s` |

**Total = 27 octets**

`last_applied_sequence` sert à mesurer la latence de bout en bout et à détecter un device qui décroche. Ce n'est
**pas** un accusé de réception : il ne déclenche aucune retransmission, TCP s'en charge
([ADR-0003](adr/0003-websocket-binaire-tcp.md)).

Trois métriques des versions antérieures ont été retirées : la **tension d'alimentation** et la **température
CPU**, faute de capteur fiable sur le matériel de référence, et le **compteur de paquets perdus**, sans objet
sur TCP. Une métrique inventée est pire qu'une métrique absente.

### 0x06 — ERROR

| Offset | Taille | Type | Champ |
|--------|--------|------|-------|
| 0 | 1 | u8 | Type = `0x06` |
| 1 | 1 | u8 | `code` |
| 2 | 2 | u16 | `msg_len` (M) |
| 4 | M | u8[] | Message UTF-8, **sans terminateur** |

**Total = 4 + M**

La longueur est explicite plutôt que délimitée par un octet nul : chercher un terminateur dans un flux binaire
est une source classique de dépassement de lecture.

`0x00` n'est le code d'aucune erreur, comme il n'est le code d'aucun message.

| Code | Signification |
|------|---------------|
| `0x01` | Message malformé |
| `0x02` | Frame trop grande pour le tampon |
| `0x03` | Géométrie incohérente avec le registre |
| `0x04` | Authentification refusée |
| `0x05` | Délai d'authentification dépassé |
| `0x06` | Version de protocole non supportée |
| `0x07` | Allocation mémoire impossible |
| `0x08` | Connexion remplacée par une plus récente |
| `0x09` | Device inconnu ou révoqué |
| `0x0A` | Bail expiré : le renderer a perdu le contact avec la plateforme |

`0x04` et `0x09` ne disent pas si le token est révoqué ou si le device a changé de renderer. Le device le demande à la
plateforme : voir [Reconnexion](#reconnexion).

---

## Arbitrage FULL / DELTA

Avant chaque envoi, le renderer compare la nouvelle image à la **dernière réellement envoyée sur cette connexion**,
calcule les deux tailles et **envoie la plus petite** :

```
fullSize  = 9 + width × height × 3
deltaSize = 7  + 5 × nombre_de_pixels_modifiés

si   aucun pixel modifié       → n'envoyer rien
sinon si deltaSize < fullSize  → DELTA_FRAME
sinon                          → FULL_FRAME
```

La règle est **exacte** : elle compare les deux coûts réels au lieu d'approcher le point de bascule par un seuil
en pourcentage. À taille égale, c'est une `FULL_FRAME`. Le point d'équilibre s'en déduit — le mode différentiel cesse
d'être rentable à partir de `(3 × width × height + 2) / 5` pixels modifiés, soit environ 60 % des pixels.

`count` tient donc toujours sur 16 bits : sur la plus grande dalle, 65 536 pixels, une `DELTA_FRAME` a au plus
39 321 entrées.

Cas particuliers, à respecter impérativement :

- **La première frame d'une session est toujours une `FULL_FRAME`.** Le renderer ne connaît pas l'état de la
  dalle avant elle.
- **Après toute reconnexion**, même immédiate, la première frame est une `FULL_FRAME`. L'état du device est
  réputé inconnu.
- Une frame identique à la dernière envoyée ne l'est pas, même si la scène a changé entre-temps, et n'avance pas
  `sequence`. Un affichage statique consomme donc zéro bande passante.

---

## Backpressure

C'est le **seul mode de défaillance réel** du chemin de données. TCP garantissant la livraison et l'ordre, il
n'y a pas de perte de frame ; en revanche, si un device consomme moins vite que le renderer ne produit, le
tampon d'émission se remplit et la latence croît sans borne.

Règle : **la dernière frame gagne.**

- Le renderer conserve au plus **une** frame en attente par device.
- Si la socket n'est pas immédiatement écrivable, la frame en attente est **remplacée**, jamais mise en file.
- Une frame remplacée est comptée comme abandonnée. Elle n'impose pas de `FULL_FRAME` : la suivante est comparée à la
  dernière frame envoyée, que TCP garantit au device de recevoir avant elle, et non à celle qui a été remplacée.

Empiler les frames produirait un affichage en retard croissant, ce qui est pire qu'un affichage qui saute des
images.

---

## Reconnexion

Le device reconnecte avec un **retrait exponentiel** — 1 s, 2 s, 4 s… plafonné à 30 s — et une part d'aléa pour
éviter que plusieurs devices ne se reconnectent en cœur après une coupure.

Seule une **session stable**, 10 s d'affichage, ramène le délai à 1 s. Ni une réponse de la plateforme, ni une session
plus brève ne le font.

Un firmware reprend les adresses qu'il connaît, sauf dans deux cas où il rappelle d'abord le [bootstrap](#bootstrap)
([ADR-0029](adr/0029-un-refus-du-renderer-rappelle-le-bootstrap.md)) :

- **Son renderer l'a refusé** par `ERROR 0x04` ou `0x09`. Le device a peut-être changé de renderer : il rappelle le
  bootstrap à la tentative suivante, et se connecte à l'adresse reçue, même si c'est la même. Si la plateforme est
  injoignable, il essaie la dernière adresse connue, puis rappelle le bootstrap à chaque tentative, jusqu'à une réponse
  utilisable ou un `CONFIG`.
- **Cinq tentatives d'affilée ont échoué.** Le renderer a peut-être changé d'adresse. Une tentative échoue quand aucune
  adresse de la liste n'a mené à un `CONFIG` ; un échec du WiFi ne compte pas. Si la plateforme est injoignable, le
  device garde ses adresses et rappelle le bootstrap cinq échecs plus tard. Un `CONFIG` remet le compte à zéro, un appel
  au bootstrap aussi.

Le device ne s'arrête donc jamais sur un refus du renderer, seulement sur un `401` de la plateforme.

Le simulateur ne se reconnecte pas seul : chaque clic sur « Connecter » refait le bootstrap. Il ne réessaie de lui-même,
un nombre borné de fois, qu'un `ERROR 0x04` reçu juste après une rotation qu'il a demandée
([ADR-0021](adr/0021-credential-du-simulateur-par-rotation.md)).

À chaque reconnexion, le cycle complet est rejoué : `DEVICE_HELLO`, `CONFIG`, puis `FULL_FRAME`.

Le keep-alive s'appuie sur le **ping/pong natif de WebSocket**. Il n'existe pas de message applicatif de
keep-alive : le redoubler au niveau applicatif n'apporterait rien
([ADR-0003](adr/0003-websocket-binaire-tcp.md)).

---

## Conformité

Une implémentation conforme doit :

- rejeter tout message dont la taille ne correspond pas à la formule de son type ;
- rejeter toute frame dont la géométrie diffère de celle négociée dans `CONFIG`, et toute `DELTA_FRAME` dont un index
  sort de cette géométrie ;
- valider une `DELTA_FRAME` en entier avant de l'appliquer, et la refuser avant la première `FULL_FRAME` de la session ;
- rejeter un `CONFIG` dont `target_fps` sort de 1 à 60, et un `ERROR` de code `0x00` ;
- traiter `wifi_rssi` comme une valeur **signée** ;
- lire toutes les valeurs multi-octets en **little-endian** ;
- n'exiger aucun en-tête HTTP personnalisé à l'ouverture de la connexion.

Le [simulateur](SIMULATOR.md) fait office d'implémentation de référence.

Les implémentations partagent des vecteurs de test, dans [`protocol/vectors/`](../protocol/vectors/README.md)
([ADR-0025](adr/0025-un-seul-depot.md)). Ils couvrent `DEVICE_HELLO`, `CONFIG`, `FULL_FRAME`,
`DELTA_FRAME` et `ERROR`, rejets compris ; `STATUS_UPDATE` recevra les siens avec son premier codec.
