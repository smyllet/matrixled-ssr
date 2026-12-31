# Modèle de données

> Vocabulaire : [glossaire](GLOSSARY.md). Décision fondatrice : [ADR-0006](adr/0006-modele-renderer-device-scene.md).

Trois entités, trois cycles de vie différents. Un contenu survit au matériel qui l'affiche ; un appareil survit
au contenu qu'on lui assigne ; un moteur de rendu sert plusieurs appareils.

```
User ──┬──▶ Renderer  (ownerId nullable : null = renderer de la plateforme)
       │        ▲
       │        │ rendererId
       ├──▶ Device ──── sceneId ────▶ Scene
       │                                ▲
       └────────────────────────────────┘
```

## Renderer

Un moteur de rendu déclaré auprès de la plateforme.

| Champ | Type | Description |
|-------|------|-------------|
| `id` | uuid | Clé primaire |
| `ownerId` | uuid \| null | Propriétaire. `null` = renderer de la plateforme |
| `name` | string | Nom lisible |
| `tokenHash` | string | Empreinte du secret du credential |
| `tokenPrefix` | string | Préfixe en clair, unique et indexé : identifie le token et sert à le retrouver |
| `isDefault` | boolean | Renderer assigné par défaut aux nouveaux devices |
| `version` | string \| null | Version annoncée à la connexion. `null` tant qu'il ne s'est pas connecté |
| `capabilities` | jsonb \| null | Primitives que ce renderer sait rendre. `null` tant qu'il ne s'est pas connecté |
| `endpoints` | jsonb \| null | Adresses annoncées, transmises telles quelles aux devices au bootstrap. Liste de 1 à 4 URL `ws://` ou `wss://` ([ADR-0016](adr/0016-transports-declares-par-le-renderer.md)). `null` tant qu'il ne s'est pas connecté |
| `status` | enum | `online` \| `offline` |
| `lastSeenAt` | timestamptz \| null | Dernier signe de vie sur le canal de contrôle : ouverture, pong au heartbeat (toutes les 30 s) ou fermeture. `null` tant qu'il ne s'est jamais connecté |
| `createdAt` / `updatedAt` | timestamptz | |

**Règles**

- Exactement un renderer porte `isDefault = true` et `ownerId = null`.
- `version`, `capabilities` et `endpoints` sont **déclarés par le renderer** à sa connexion. Ce sont des données
  non fiables : Adonis les valide et les borne avant de les persister. Pour `endpoints`, la borne est de 1 à 4
  entrées d'au plus 255 caractères, chacune une URL en `ws://` ou `wss://` — une liste vide n'est pas une
  déclaration, c'est `null`.
- `status` et `lastSeenAt` sont dérivés de l'état de la connexion de contrôle, jamais renseignés par une requête.
  Au démarrage d'Adonis, tout renderer resté `online` est remis `offline`
  ([ADR-0024](adr/0024-canal-de-controle-sur-le-serveur-http.md)).

## Device

Un appareil qui affiche : matériel ou simulateur.

| Champ | Type | Description |
|-------|------|-------------|
| `id` | uuid | Clé primaire |
| `userId` | uuid | Propriétaire |
| `rendererId` | uuid | Renderer qui sert ce device |
| `sceneId` | uuid \| null | Scène assignée. `null` = écran noir. La géométrie du device doit être un multiple entier de celle de la scène ([ADR-0018](adr/0018-geometrie-native-de-la-scene.md)) |
| `name` | string | Nom lisible, 3 à 100 caractères |
| `tokenHash` | string | Empreinte du secret du credential |
| `tokenPrefix` | string | Préfixe en clair, unique et indexé |
| `panelType` | enum | `hub75` — seule valeur supportée ([ADR-0005](adr/0005-hub75-dabord.md)) |
| `kind` | enum | `hardware` \| `simulator`. Nature du device, choisie à la création et non modifiable ensuite ([ADR-0020](adr/0020-simulateur-device-declare.md)) |
| `width` / `height` | integer | Géométrie totale en pixels |
| `chainLength` | integer | Nombre de dalles chaînées. Défaut 1 |
| `brightness` | integer | Luminosité de la dalle, 0 à 255. Défaut 128 |
| `maxFps` | integer \| null | Plafond d'émission, 1 à 60. `null` = aucun plafond, valeur par défaut ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)) |
| `offlineGrace` | integer \| null | Secondes pendant lesquelles le renderer peut servir ce device sans contact avec la plateforme. `null` = illimité. Défaut 604 800, soit 7 jours ([ADR-0015](adr/0015-bail-de-session-device.md)) |
| `firmwareVersion` | string \| null | Déclarée par le device |
| `protocolVersion` | integer \| null | Déclarée par le device |
| `status` | enum | `online` \| `offline` \| `error` |
| `lastSeenAt` | timestamptz \| null | |
| `ipAddress` | inet \| null | Dernière adresse observée |
| `createdAt` / `updatedAt` | timestamptz | |

**Règles**

- `width × height ≤ 65 536`. La limite dérive de l'index de pixel sur 16 bits du protocole
  ([PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md)), soit 256×256 au maximum.
- `1 ≤ maxFps ≤ 60` quand il n'est pas `null`. Borné à l'écriture, comme la cadence de la scène : la valeur part
  telle quelle vers le renderer puis vers le device, et rien en aval ne la revalide.
- La cadence n'appartient pas au device : il n'en pose qu'un plafond. Un device plafonné reçoit une frame sur
  `n = ⌈scene.targetFps / maxFps⌉`, donc une cadence effective qui est un **sous-multiple exact** de celle de la
  scène ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)).
- `offlineGrace` est le curseur entre révocation rapide et autonomie longue. Le mettre à `null` rend la fenêtre
  d'exposition de ce device infinie : c'est un choix légitime pour une dalle sans donnée sensible, jamais un
  défaut.
- `width` et `height` sont strictement positifs.
- `kind` se choisit à la création et ne change plus. Un device simulateur n'est pas une dalle qu'un onglet
  remplace : c'est un device à part entière, avec son token et sa géométrie, et le simulateur ne propose que les
  devices `kind = simulator` ([ADR-0020](adr/0020-simulateur-device-declare.md)).
- `kind` **ne voyage pas sur le plan de contrôle** : le renderer l'ignore, et le doit. La règle est tenue par
  l'API et le dashboard ; ce n'est pas une frontière d'authentification, rien dans le protocole device ne
  distinguant un navigateur d'un firmware.
- `firmwareVersion`, `protocolVersion`, `status`, `lastSeenAt` et `ipAddress` sont **observés**, jamais saisis.
- Un device appartient à un utilisateur ; son renderer peut appartenir à un autre utilisateur uniquement s'il
  s'agit du renderer de la plateforme.

## Scene

Un contenu à afficher.

| Champ | Type | Description |
|-------|------|-------------|
| `id` | uuid | Clé primaire |
| `userId` | uuid | Propriétaire |
| `name` | string | Nom lisible, 3 à 100 caractères |
| `width` / `height` | integer | Géométrie native, celle pour laquelle la scène est écrite ([ADR-0018](adr/0018-geometrie-native-de-la-scene.md)) |
| `targetFps` | integer | Cadence à laquelle la scène est évaluée, 1 à 60. Défaut 30 ([ADR-0019](adr/0019-cadence-portee-par-la-scene.md)) |
| `config` | jsonb | Configuration versionnée et validée |
| `version` | integer | Incrémenté à chaque modification, sert au diff du plan de contrôle |
| `createdAt` / `updatedAt` | timestamptz | |

**Règles**

- `width × height ≤ 65 536`, comme pour un device : une scène plus grande que le maximum du protocole ne
  pourrait être affichée nulle part.
- `1 ≤ targetFps ≤ 60`. C'est la scène qui décide de sa cadence : une horloge n'a rien à recalculer trente fois
  par seconde, un texte défilant si.
- Une scène ne peut être assignée qu'à un device dont la géométrie est un **multiple entier de la sienne, de
  même facteur sur les deux axes** — `device.width = k × scene.width` et `device.height = k × scene.height`,
  `k` entier ≥ 1. Le renderer réplique alors chaque pixel en un bloc `k×k`
  ([ADR-0018](adr/0018-geometrie-native-de-la-scene.md)).
- Changer la géométrie d'un device ou d'une scène doit être refusé, ou désassigner explicitement : une paire
  incompatible ne reste jamais en base.

### Configuration de scène

`config` n'est **pas** un objet libre. Elle porte un numéro de version en tête et est validée par un schéma
VineJS à l'écriture. Le précédent existe : la V1 validait déjà sa configuration de rendu par un schéma versionné.

```jsonc
{
  "version": 1,
  "nodes": [
    { "type": "text", "text": "Été à Nîmes", "x": 0, "y": 9, "color": "#ffb020", "size": "medium",
      "scroll": { "direction": "left", "speed": 20 } }
  ]
}
```

Les nœuds sont dessinés **dans l'ordre**, le dernier par-dessus, sur un fond noir. Une scène sans nœud est noire. Un nœud
de `type` inconnu, ou dont un champ est invalide, est refusé par une erreur de validation.

Le dashboard modifie cette configuration sur la page `/scenes/<id>`, ouverte depuis la liste des scènes. Elle ajoute,
modifie, réordonne et supprime des textes, puis enregistre le `config` entier. Elle vérifie les mêmes règles que l'API,
et une erreur s'affiche sous le champ concerné sans effacer la saisie. Un refus de l'API y reste tant que le champ garde
la valeur refusée. Elle n'a pas d'aperçu : le [simulateur](SIMULATOR.md) montre le résultat.

#### Le nœud `text`

Une ligne de texte, fixe ou défilante. Deux lignes sont deux nœuds.

| Champ | Type | Description |
|-------|------|-------------|
| `type` | `"text"` | |
| `text` | string | 1 à 500 points de code Unicode. Caractères de contrôle et sauts de ligne refusés. Enregistré en forme NFC, pour qu'un « é » écrit en deux points de code trouve son glyphe, et sans les espaces, tabulations et sauts de ligne de début et de fin, que l'API retire de toute chaîne avant de la valider |
| `x` / `y` | integer | Coin haut gauche du texte, en pixels de la scène depuis son coin haut gauche. De -65 536 à 65 536 |
| `color` | string | `#rrggbb`, en majuscules ou en minuscules |
| `size` | enum, facultatif | `small` (caractères de 5×8), `medium` (6×13) ou `large` (10×20). Absent ou `null`, il vaut `medium` |
| `scroll` | objet, facultatif | Absent ou `null`, le texte est fixe |
| `scroll.direction` | enum | `left` ou `right`, le sens dans lequel le texte se déplace |
| `scroll.speed` | integer | 1 à 200 pixels de la scène **par seconde**, quel que soit `targetFps` |

- Seuls les pixels des lettres sont peints : ce qui est dessous reste visible entre elles.
- Ce qui dépasse de la scène est coupé, sans erreur.
- Un caractère absent de la police s'affiche « � » ([ADR-0031](adr/0031-polices-bitmap-embarquees.md)).
- Un texte défilant part de `x`, sort entièrement de la scène, puis rentre par le bord opposé, sans fin. Un tour fait
  `largeur de la scène + largeur du texte` pixels. Un `x` hors de ce trajet y est ramené modulo un tour. Pour que le
  texte entre par la droite dès le départ, donner à `x` la largeur de la scène.
- Le défilement repart de `x` quand la scène est modifiée, ou quand plus aucun device ne l'affichait.

**Ce qui est spécifié aujourd'hui** : l'enveloppe est versionnée, validée à l'écriture, et son numéro de version
est le point d'entrée de toute migration future.

**Ce qui est volontairement laissé ouvert** : la suite du catalogue, qui se remplit avec les fonctionnalités. Il ne
contient aujourd'hui que `text`. Figer les autres primitives avant de les avoir conçues n'apporterait rien.

Chaque primitive ajoutée au catalogue doit apparaître dans le vocabulaire de capacités
([SELF-HOSTING.md](SELF-HOSTING.md)), sans quoi un renderer en retard de version afficherait un résultat faux au
lieu de refuser la scène.

## Credentials

Les tokens de renderer et de device suivent la même règle, et le même format
([ADR-0012](adr/0012-format-des-tokens.md)) :

```
mxr_2f9c1ab34d7e_9a8b…   renderer
mxd_71ce04ba82df_4d2f…   device
   └─ préfixe            └─ secret
```

- générés à l'appairage, **affichés une seule fois** ;
- seul le secret est stocké, **haché** — `tokenHash` — jamais en clair ;
- `tokenPrefix` reste en clair, unique et indexé. Il a deux rôles : identifier un token dans une interface ou un
  journal sans le divulguer, et **le retrouver**. Un client présente son token sans identifiant — le préfixe est
  ce qui le rattache à une ligne, puisqu'une empreinte salée ne se recherche pas.
- l'étiquette de tête porte la portée : un token de device présenté sur le canal renderer est rejeté sans même
  vérifier le secret.
- un credential se **remplace**, il ne se relit pas. La rotation crée un nouveau secret — affiché une fois lui
  aussi — et invalide immédiatement le précédent. C'est la réponse à une fuite, le moyen de donner un token à une carte qui
  n'a pas celui du device ([PROTOCOL-USB.md](PROTOCOL-USB.md#token)), et le moyen par lequel le
  simulateur obtient un token utilisable au clic sur « Connecter »
  ([ADR-0021](adr/0021-credential-du-simulateur-par-rotation.md)). Route : `POST /api/v1/devices/:id/credential`
  pour un device, `POST /api/v1/renderers/:id/token` pour un renderer, réservées au propriétaire.

**Une exception : le renderer de la plateforme.** Il n'a pas de propriétaire, donc personne ne peut l'appairer
depuis l'interface. Son credential est déclaré par le déploiement dans `PLATFORM_RENDERER_TOKEN` et appliqué au
démarrage ; le changer et redémarrer vaut rotation
([ADR-0013](adr/0013-provisionnement-du-renderer-plateforme.md)).

Le renderer reçoit l'**empreinte** des tokens de ses devices et hache le token qu'on lui présente pour comparer.
C'est ce qui rend acceptable la réplication chez un tiers imposée par
[ADR-0008](adr/0008-renderer-autonome.md) : un renderer compromis ne livre pas de credentials réutilisables.

La V1 stockait le token en clair. Ce n'est plus acceptable dès lors qu'un renderer peut être hébergé par un
tiers.
