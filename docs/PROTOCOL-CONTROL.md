# Protocole de contrôle

> **Version de l'enveloppe** : 1
> Décisions : [ADR-0007](adr/0007-plan-de-controle-wss.md) (WSS sortant, JSON versionné),
> [ADR-0004](adr/0004-device-vers-renderer.md) (Adonis seul propriétaire de la base),
> [ADR-0008](adr/0008-renderer-autonome.md) (autonomie hors ligne),
> [ADR-0017](adr/0017-rendu-mutualise.md) (scènes normalisées dans le registre),
> [ADR-0026](adr/0026-registre-complet-a-chaque-changement.md) (registre complet à chaque changement).

Ce document spécifie le canal entre un **renderer** et **AdonisJS** : configuration et registre dans un sens,
état dans l'autre.

> **État actuel.** La [forme du canal](#forme-du-canal) (#26), l'enveloppe, `renderer.hello`, `sync.full` et le refus d'une
> rotation sont implémentés des deux côtés (#89), l'enregistrement du registre et le [bail](#le-contact-et-le-bail) côté
> renderer (#32). `device.status`, `renderer.metrics` et la [négociation de capacités](#négociation-de-capacités) ne le
> sont pas : les capacités déclarées sont enregistrées, sans être comparées aux scènes assignées.

## Forme du canal

**Le renderer compose vers Adonis**, en WSS, et maintient la connexion ouverte. Jamais l'inverse : un renderer
auto-hébergé est derrière NAT et ne peut recevoir aucune connexion entrante. Cette hypothèse est structurante et
tient dans toute la documentation.

```
Renderer ──── WSS ────▶ wss://plateforme/api/v1/renderer/control
         ◀───────────── configuration, assignations, révocations
         ─────────────▶ état des devices, télémétrie
```

L'authentification se fait par en-tête `Authorization: Bearer <token renderer>` à l'ouverture. Contrairement au
chemin device, aucune contrainte navigateur ne s'applique ici — un renderer est toujours un programme.

Le format est du **JSON**, ce qui n'est pas une entorse au principe « binaire uniquement » : celui-ci ne vaut
que pour le chemin device, où le coût de parsing est payé trente fois par seconde sur un microcontrôleur. Ici le
trafic est événementiel.

### Cycle de vie de la connexion

Les choix ci-dessous sont justifiés par [ADR-0024](adr/0024-canal-de-controle-sur-le-serveur-http.md).

- **Handshake** : un token absent, invalide ou d'un autre scope (un token device, par exemple) est refusé par
  une réponse HTTP `401`, avant tout `101`. Le corps est celui des autres erreurs de l'API :
  `{ "errors": [{ "message": "Unauthorized access" }] }`.
- **Présence** : l'ouverture passe le renderer `online`, la fermeture le repasse `offline`. `lastSeenAt` est
  écrit à ces deux moments et à chaque pong répondu au heartbeat. Chaque écriture est notifiée au dashboard
  par `renderer.updated`.
- **Heartbeat** : Adonis envoie un ping WebSocket toutes les 30 s. Une connexion restée sans pong entre deux
  pings est coupée, si bien qu'une coupure silencieuse est détectée en une minute au plus.
- **Taille** : un message entrant de plus de 64 Kio ferme la connexion.
- **Une connexion par renderer** : une nouvelle connexion remplace la précédente, qui est fermée.
- **Révocation** : renouveler le token d'un renderer ou le supprimer ferme sa connexion, y compris quand la
  révocation tombe pendant le handshake.
- **Arrêt de la plateforme** : chaque connexion est fermée en `1001` et le renderer passe `offline` avant que le
  process ne s'arrête. Un renderer qui ne répond pas à la fermeture est coupé au bout de 2 s.

Codes de fermeture émis par Adonis :

| Code | Sens | Le renderer doit |
|------|------|------------------|
| `1001` | La plateforme s'arrête | reconnecter, avec son backoff : tant que l'arrêt dure, le handshake répond `503` |
| `1011` | Incident de la plateforme : elle n'a pas pu vérifier le credential, enregistrer le `renderer.hello` ou envoyer le registre | reconnecter, avec son backoff : le token est peut-être valide, et le registre est renvoyé à la reconnexion |
| `4000` | `renderer.hello` refusé : le motif accompagne le code | ne pas reconnecter : le même message serait refusé |
| `4001` | Remplacée par une connexion plus récente du même renderer | ne rien faire : la connexion qui gagne est la sienne |
| `4003` | Credential révoqué : token renouvelé, ou renderer supprimé | ne pas reconnecter avec ce token, qui sera refusé |

Un refus définitif — `401` au handshake, `4000`, `4001` ou `4003` — arrête les tentatives et se journalise avec sa cause.
Le renderer continue de servir le registre qu'il détient, reçu ou relu de son disque, tant que les
[baux](#le-contact-et-le-bail) courent. S'il n'en a aucun, il n'a rien à servir et s'arrête en erreur : c'est une
mauvaise configuration, à montrer au démarrage. Tout autre échec se réessaie avec le backoff.

## Enveloppe

Tout message est un objet JSON de cette forme :

```jsonc
{
  "v": 1,                    // version de l'enveloppe
  "type": "sync.full",       // nom du message
  "id": "01J9…",             // identifiant du message, unique, pour la corrélation dans les journaux
  "payload": { }
}
```

Le contrat n'étant garanti par aucun compilateur ([ADR-0002](adr/0002-renderer-en-go.md) introduit une frontière
de langages), `v` est **obligatoire** et vérifié à la réception. Un message dont la version majeure est inconnue
est ignoré et journalisé, jamais interprété au mieux.

Un `type` inconnu est traité de même. Un message qui n'est pas une enveloppe valide est ignoré et journalisé, sans
fermer la connexion.

[`protocol/control/`](../protocol/control/README.md) contient un exemple de chaque message implémenté, lu par les tests
des deux côtés.

---

## Renderer → Adonis

### `renderer.hello`

Premier message après l'ouverture. Il porte la version et les capacités du renderer, et les
adresses où ses devices peuvent le joindre. Tant qu'il n'est pas arrivé, Adonis n'envoie rien.
Un second `renderer.hello` sur la même connexion est ignoré : un renderer dont les adresses changent se reconnecte.

```jsonc
{
  "v": 1, "type": "renderer.hello", "id": "…",
  "payload": {
    "version": "0.3.1",
    "protocol_versions": [1],
    "capabilities": {
      "panel_types": ["hub75"],
      "scene_schema_versions": [1],
      "scene_nodes": ["text"],
      "max_devices": 32,
      "max_pixels_per_device": 65536
    },
    "endpoints": ["wss://renderer.lan:8889", "ws://192.168.1.50:8889"]
  }
}
```

`version`, `capabilities` et `endpoints` sont **déclarés par le renderer**. Ce sont des données non fiables :
Adonis les valide et les borne avant de les persister ([ARCHITECTURE.md](ARCHITECTURE.md#frontière-de-confiance)).

`endpoints` est une **liste** : un renderer peut être joignable en `wss://`, en `ws://`, ou les deux. Adonis la
transmet telle quelle au bootstrap et **ne choisit pas** à la place du client
([ADR-0016](adr/0016-transports-declares-par-le-renderer.md)). Il ne peut d'ailleurs rien vérifier : un renderer
auto-hébergé lui est injoignable.

Ce qu'il fait, c'est **borner** : de 1 à 4 entrées, chacune une URL en `ws://` ou `wss://` d'au plus 255
caractères. Un `hello` qui dépasse est refusé en entier, rien n'est enregistré et la connexion
est fermée en `4000` — la borne protège la taille de la ligne, elle ne cherche pas à
deviner quelle adresse était la bonne.

`version` est libre. Le renderer du dépôt y met celle de son image : `X.Y.Z`, `sha-…` pour un commit de `main`, `dev` pour un
build local. Elle fait au plus 50 caractères ; chaque liste de `capabilities` au plus 100 entrées. `max_devices` et
`max_pixels_per_device` sont des entiers positifs, le second d'au plus 65 536. Un champ inconnu est ignoré.

### `device.status`

État observé d'un device, émis à chaque changement et périodiquement.

```jsonc
{
  "v": 1, "type": "device.status", "id": "…",
  "payload": {
    "device_id": "…",
    "status": "online",
    "last_seen_at": "2026-08-30T12:00:00Z",
    "ip_address": "192.168.1.42",
    "firmware_version": "1.0",
    "protocol_version": 1,
    "metrics": {
      "fps": 29.8,
      "frames_applied": 128400,
      "last_applied_sequence": 128400,
      "wifi_rssi": -54,
      "free_heap": 180224,
      "free_psram": 1835008,
      "uptime_s": 4280
    }
  }
}
```

**Adonis n'accorde aucune confiance à ce message.** Il vérifie que `device_id` est bien assigné à ce renderer —
un renderer ne peut pas revendiquer un device qui ne lui appartient pas — puis borne chaque métrique avant de la
persister.

### `renderer.metrics`

Télémétrie agrégée du renderer : nombre de devices servis, frames émises, octets émis, charge.

---

## Adonis → Renderer

### `sync.full`

Registre complet des devices assignés à ce renderer, et des scènes qu'ils référencent. C'est le **seul** message de ce
sens ([ADR-0026](adr/0026-registre-complet-a-chaque-changement.md)). Adonis l'envoie :

- en réponse à `renderer.hello` ;
- après chaque changement d'un device assigné ou d'une scène référencée. Un device déplacé d'un renderer à l'autre
  concerne les deux.

```jsonc
{
  "v": 1, "type": "sync.full", "id": "…",
  "payload": {
    "scenes": [
      { "scene_id": "…", "version": 12, "width": 64, "height": 32, "target_fps": 30,
        "config": { "version": 1, "nodes": [] } }
    ],
    "devices": [
      {
        "device_id": "…",
        "token_prefix": "71ce04ba82df",
        "token_hash": "$scrypt$n=16384,r=8,p=1$…$…",
        "panel_type": "hub75",
        "width": 64, "height": 32, "chain_length": 1,
        "brightness": 128,
        "max_fps": null,
        "offline_grace": 604800,
        "scene_id": "…"
      }
    ]
  }
}
```

**Les scènes sont une section à part, et un device n'en porte que la référence.** Le modèle lie déjà N devices à
une scène ([DATA-MODEL.md](DATA-MODEL.md#scene)) ; recopier la configuration dans chaque entrée de device aurait
autorisé deux copies divergentes d'une même scène en une même version, et aurait présenté comme N contenus
indépendants ce que le renderer doit calculer une seule fois ([ADR-0017](adr/0017-rendu-mutualise.md)).

Une scène porte **sa** géométrie, distincte de celle du device : le renderer l'évalue en natif puis réplique
chaque pixel en un bloc `k×k`, où `k` est le rapport entier entre les deux
([ADR-0018](adr/0018-geometrie-native-de-la-scene.md)). Adonis n'assigne jamais une paire dont le rapport n'est
pas un entier identique sur les deux axes ; le renderer qui en reçoit une malgré tout refuse la scène et
journalise, il ne redimensionne pas au mieux.

**La cadence est portée par la scène**, `max_fps` n'étant qu'un plafond d'émission par device — `null` la
plupart du temps ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)). Le renderer évalue à `target_fps` et
n'émet qu'une frame sur `n = ⌈target_fps / max_fps⌉` vers un device plafonné. Il calcule aussi la cadence effective
transmise dans `CONFIG` : `target_fps / n`, arrondie à l'entier le plus proche et jamais inférieure à 1.

`offline_grace` est la durée du [bail de session](#révocation-et-fenêtre-dexposition) en secondes, au moins 1, `null` pour
un bail illimité. Le champ est obligatoire : absent, il ne vaut pas `null`, et le registre est rejeté.

`scene_id` vaut `null` pour un device sans scène assignée — écran noir, et une cadence de 1 dans `CONFIG`. Tout
`scene_id` référencé par un device **doit** figurer dans `scenes` ; un message qui référence une scène absente est
rejeté en entier plutôt qu'appliqué partiellement. Une scène qu'aucun device ne référence n'est pas envoyée.

**Seule exception, `config`.** Si le renderer ne sait pas dessiner celle d'une scène — version d'enveloppe ou `type` de
nœud inconnus, champ invalide —, il applique le registre, affiche cette scène en noir et le signale dans son journal.
Rejeter le registre pour elle priverait de mise à jour les devices de tous les autres utilisateurs.

Le renderer reçoit **l'empreinte** du token, jamais le token. C'est ce qui rend acceptable sa réplication chez un
tiers ([DATA-MODEL.md](DATA-MODEL.md#credentials)).

Il reçoit aussi le **préfixe**, et il en a besoin : un `DEVICE_HELLO` ne porte que le token, sans identifiant de
device ([PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md#authentification)). Le préfixe est ce qui rattache le token
présenté à une entrée du cache ; l'empreinte ne sert qu'ensuite, à vérifier le secret
([ADR-0012](adr/0012-format-des-tokens.md)). Elle porte sur **le secret seul**, pas sur le token entier, au format PHC :
`$scrypt$n=…,r=…,p=…$<sel>$<empreinte>`, sel et empreinte en base64 sans remplissage. Le renderer lit les paramètres
dans l'empreinte et refuse ceux qui dépassent ce qu'il accepte de calculer.

Il ne reçoit **que ses propres devices assignés**, jamais le registre global. Sur le renderer par défaut, qui est
multi-tenant, cette restriction est la frontière d'isolation entre utilisateurs.

#### Ce que le renderer en fait

Il compare le registre reçu au sien, device par device :

| Changement constaté | Effet sur la connexion du device |
|---------------------|----------------------------------|
| Device absent du nouveau registre | `ERROR 0x09`, fermeture, entrée purgée |
| Credential remplacé (`token_prefix` ou `token_hash`) | `ERROR 0x09`, fermeture : le token présenté n'est plus valide |
| Géométrie modifiée | `ERROR 0x03`, fermeture : la géométrie se négocie à la connexion |
| Luminosité ou cadence effective modifiée | nouveau `CONFIG`, sans reconnexion |
| Scène assignée ou modifiée | l'image change, sans reconnexion |
| `offline_grace` modifié | aucun : la nouvelle durée compte depuis le dernier contact |
| Rien | rien |

Une scène que plus aucun device ne référence est oubliée.

#### Rotation d'un credential

La rotation est la réponse à une fuite pour n'importe quel device ([ADR-0012](adr/0012-format-des-tokens.md)), et le
moyen par lequel le simulateur obtient un token utilisable
([ADR-0021](adr/0021-credential-du-simulateur-par-rotation.md)).

Adonis envoie le registre portant la nouvelle empreinte **avant** de rendre le secret à son demandeur. Il refuse la
rotation, par une réponse `409`, quand le renderer n'a pas de connexion de contrôle ouverte : un secret que le renderer
ne peut pas apprendre ne servirait qu'à détruire le précédent. Une connexion dont le `renderer.hello` n'a pas encore été
accepté compte comme absente, puisque rien ne peut y être envoyé. La réponse nomme la cause par le code
`E_RENDERER_OFFLINE`.

---

## Resynchronisation

Une architecture à état partagé aurait fourni la resynchronisation gratuitement. C'est le coût assumé de
[ADR-0007](adr/0007-plan-de-controle-wss.md), et il doit donc être spécifié explicitement.

```
1. Le renderer (re)connecte et envoie renderer.hello.
2. Adonis répond par sync.full, le registre complet.
3. Le renderer compare, applique la différence, et remplace son registre.
```

Appliquer un `sync.full` est **idempotent** : le rejouer ne produit aucun effet de bord, puisque la comparaison ne trouve
rien. C'est ce qui rend la reprise sûre après une coupure de durée quelconque.

Adonis envoie les registres d'un renderer dans l'ordre où il les a lus en base : le dernier reçu est toujours le plus
récent. Plusieurs changements rapprochés peuvent donner un seul message.

Le renderer reconnecte avec un retrait exponentiel — 1 s, 2 s, 4 s… plafonné à 30 s, avec une part d'aléa — et
**continue de servir ses devices pendant toute la coupure** ([ADR-0008](adr/0008-renderer-autonome.md)).

---

## Révocation et fenêtre d'exposition

Le renderer met en cache les empreintes de tokens device pour rester autonome. Une révocation n'est donc pas
instantanée. Trois mécanismes bornent la fenêtre :

1. **Envoi immédiat** — le `sync.full` qui ne porte plus le device, ou plus la même empreinte, est appliqué dès
   réception, connexion fermée.
2. **Bail de session** — chaque device porte un `offlineGrace`. Passé ce délai sans contact de contrôle
   réussi, le renderer ferme la connexion avec `ERROR 0x0A` et refuse les reconnexions jusqu'au rétablissement.
   La coupure vise **aussi les connexions établies** : le lien renderer → device étant permanent
   ([ADR-0001](adr/0001-streaming-de-frames.md)), une expiration qui ne filtrerait que les reconnexions ne
   s'appliquerait jamais à une dalle allumée ([ADR-0015](adr/0015-bail-de-session-device.md)).
3. **Comportement hors ligne** — un renderer déconnecté continue de servir les devices déjà authentifiés dont le
   bail court encore. C'est le compromis explicite de [ADR-0008](adr/0008-renderer-autonome.md) : la dalle du
   salon survit à une panne, au prix d'un délai de révocation — mais ce délai est désormais fini et réglable par
   dalle, au lieu d'être illimité.

Le déclencheur du point 2 est **l'absence de contact**, non la réception d'un message : une révocation ne
peut pas traverser un canal coupé, et c'est précisément quand le canal est coupé qu'on ne peut plus rien
révoquer.

### Le contact et le bail

**Un contact réussi** est l'un de ces deux événements :

- un `sync.full` valide est appliqué ;
- Adonis répond au ping WebSocket du renderer, envoyé toutes les 30 s, sur une connexion où le dernier `sync.full` reçu a
  été appliqué.

Une connexion ouverte ne suffit donc pas, ni un ping répondu après un `sync.full` rejeté : le renderer servirait
indéfiniment un registre périmé, qui contient peut-être un device révoqué. Un refus (`401`, `4000`, `4001`, `4003`) n'est
pas un contact non plus.

**Un contact réarme tous les baux.** Le bail d'un device expire quand son `offline_grace` s'est écoulé depuis le dernier
contact. Le renderer le vérifie chaque seconde pour les connexions établies, et à chaque authentification **après** le
token : un client au token faux reçoit `0x04`, et n'apprend rien de l'état du renderer.

Deux contacts pouvant être séparés de 50 s sur un lien sain, un bail de moins d'une minute dure **une minute** : il
expirerait sinon en boucle, plateforme joignable.

**L'horodatage survit au redémarrage**, avec le registre. Le renderer l'enregistre à chaque registre appliqué, à son arrêt,
et régulièrement entre les deux, avec quelques minutes de retard au plus. Sinon, un renderer resté des jours sans recevoir de
registre redémarrerait avec des baux déjà expirés. Ce retard ne peut que raccourcir un bail. Après un `4001`, il n'enregistre
plus rien : la connexion qui l'a remplacé peut venir d'une instance qui partage son fichier, et dont l'état est plus récent.

**En fonctionnement, la durée se mesure sur une horloge monotone**, que le réglage de l'heure n'affecte pas. L'horloge
système ne sert qu'à compter le temps passé arrêté. Un redémarrage n'allonge donc pas un bail, sauf si elle a reculé : en
deçà du dernier enregistrement, le bail reprend où il en était à ce moment, et le temps passé arrêté n'est pas compté.

La définition du contact et la durée minimale sont motivées dans
l'[ADR-0027](adr/0027-contact-et-etat-local-du-renderer.md).

Une révocation vraiment immédiate imposerait de déléguer la validation à Adonis, alternative écartée parce
qu'elle éteindrait toutes les dalles en cas de panne de la plateforme.

---

## Négociation de capacités

Un renderer auto-hébergé sera toujours en retard d'une version sur la plateforme. Sans négociation, il
afficherait un résultat faux au lieu de refuser proprement.

À la réception de `renderer.hello`, Adonis compare les capacités déclarées aux exigences des scènes assignées :

- une scène dont la `version` de schéma n'est pas supportée **n'est pas assignée** ;
- une scène utilisant une primitive absente de `scene_nodes` **n'est pas assignée** ;
- un device dont la géométrie dépasse `max_pixels_per_device` **n'est pas assigné** ;
- au-delà de `max_devices`, l'assignation est refusée.

Chaque refus est remonté à l'utilisateur dans le dashboard avec sa cause. **Un refus explicite vaut mieux qu'un
affichage faux.**

Le vocabulaire de `scene_nodes` ne contient aujourd'hui que `text`, et se remplit avec les primitives.
Voir [SELF-HOSTING.md](SELF-HOSTING.md).
