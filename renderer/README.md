# Renderer

Calcule les images et les envoie aux devices par le [protocole device](../docs/PROTOCOL-DEVICE.md). Il apprend de la
plateforme, par le [protocole de contrôle](../docs/PROTOCOL-CONTROL.md), quels devices servir et quelles scènes ils
affichent.

Il est **incomplet** : il ne dessine que des textes, fixes ou défilants, seule primitive du
[catalogue](../docs/DATA-MODEL.md#configuration-de-scène) à ce jour. Il ne remonte ni état ni métriques.

## Lancer

Prérequis : la version de Go indiquée dans `go.mod`, et la plateforme démarrée
([démarrage](../README.md#démarrage)).

Le renderer présente un token `mxr_…` à la plateforme. En local, le plus simple est de prendre la place du renderer
par défaut, dont le token se déclare dans `webapp/apps/backend/.env`. En générer un, puis relancer `pnpm dev` :

```bash
printf 'PLATFORM_RENDERER_TOKEN=mxr_%s_%s\n' "$(openssl rand -hex 6)" "$(openssl rand -hex 32)"
```

La ligne affichée remplace celle, vide, du `.env`. Puis, depuis `renderer/`, avec le même token :

```bash
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_… go run ./cmd/renderer
```

Le journal affiche `registry applied` avec le nombre de devices et de scènes reçus. Aucun token n'y figure.

| Variable | Défaut | Contenu |
|----------|--------|---------|
| `RENDERER_PLATFORM_URL` | — (obligatoire) | Adresse de base de la plateforme, en `http`, `https`, `ws` ou `wss`. Le chemin du canal de contrôle y est ajouté |
| `RENDERER_TOKEN` | — (obligatoire) | Token de ce renderer, `mxr_<préfixe>_<secret>` |
| `RENDERER_LISTEN_ADDR` | `127.0.0.1:8889` | Adresse d'écoute. `0.0.0.0:8889` ouvre le renderer au réseau local |
| `RENDERER_ENDPOINTS` | `ws://<adresse d'écoute>/` | Adresses où les devices joignent ce renderer, déclarées à la plateforme : de 1 à 4 URL `ws://` ou `wss://` de 255 caractères au plus, séparées par des virgules. **Obligatoire** quand l'adresse d'écoute ne désigne aucune machine, comme `0.0.0.0` |
| `RENDERER_STATE_FILE` | `matrixled-renderer/state.json` dans le dossier de configuration de l'utilisateur (`$XDG_CONFIG_HOME` ou `~/.config` sous Linux) | Fichier où le renderer garde son état, créé au besoin avec son dossier. **Obligatoire** quand ce dossier est inconnu, par exemple pour un service sans `HOME` |

Pour une dalle du réseau local :

```bash
RENDERER_LISTEN_ADDR=0.0.0.0:8889 RENDERER_ENDPOINTS=ws://192.168.1.10:8889/ \
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_… go run ./cmd/renderer
```

Le device se connecte à `ws://127.0.0.1:8889/`. Le chemin est ignoré, pour qu'un reverse proxy puisse s'en servir afin de
partager un nom de domaine entre le renderer et la plateforme, par exemple `wss://matrixled.example.com/device-stream`. Sans
proxy, la connexion n'est pas chiffrée : le token circule en
clair. Tant qu'aucun registre n'a été reçu ni relu du disque, la connexion est refusée par une
réponse HTTP `503`, que le device réessaie.
Pour voir l'image sans matériel, voir le
[simulateur](../docs/SIMULATOR.md#lancer-le-renderer-et-le-simulateur). `Ctrl+C` ou `SIGTERM` ferme les connexions et arrête le programme.

## Quand la plateforme ne répond pas

Le renderer se reconnecte après 1, 2, 4, 8, 16 puis 24 s, délais allongés d'une part aléatoire d'un quart au plus, et
continue de servir ses devices. Un refus définitif (token inconnu ou révoqué, `renderer.hello` refusé, connexion
remplacée par une plus récente) arrête les essais. La cause est dans le journal. S'il n'a aucun registre, ni reçu ni relu du
disque, le programme s'arrête en erreur.

Chaque device n'est servi que pendant la durée de son **bail**, `offline_grace`, depuis le dernier contact avec la plateforme.
Ensuite sa connexion est fermée et ses reconnexions sont refusées en `ERROR 0x0A`, jusqu'au contact suivant. Les règles
exactes sont dans le [protocole de contrôle](../docs/PROTOCOL-CONTROL.md#le-contact-et-le-bail).

## Ce qui survit à un redémarrage

Le dernier registre et la date du dernier contact sont écrits dans `RENDERER_STATE_FILE` à chaque registre reçu, toutes les
5 minutes et à l'arrêt. Le fichier contient les empreintes des tokens des devices, en `0600`.

- Illisible, corrompu ou d'un format inconnu, il est ignoré : `saved state ignored` dans le journal, avec la raison.
- Enregistré pour une autre `RENDERER_PLATFORM_URL` ou un autre préfixe de token, il est ignoré aussi, puis remplacé au
  premier registre reçu. Lancer deux renderers sur la même machine demande donc deux fichiers.
- Après un arrêt brutal, le dernier contact relu peut dater de 5 minutes de trop, au plus : les baux en sont raccourcis
  d'autant.
- Le fichier porte la date de son écriture, pour reconnaître une horloge système qui a reculé. Une horloge avancée à tort
  peut faire expirer un bail trop tôt, jusqu'au prochain contact.
- Le temps pendant lequel la machine est en veille n'est pas compté sous Linux.
- Un renderer remplacé par une connexion plus récente (`4001`) ne l'écrit plus : l'instance qui a pris le relais, lors d'une
  mise à jour par exemple, peut utiliser le même.
- S'il ne peut pas être écrit, le service continue : `state not saved` dans le journal, et un nouvel essai 5 minutes plus
  tard au plus.

## Ce que la scène doit montrer

Ses textes, sur un fond noir. Un device sans scène est noir, comme une scène sans nœud : c'est le cas de celles que crée le
dashboard, qui n'a pas encore d'éditeur.

Pour créer une scène avec du texte, se connecter au dashboard et exécuter dans la console du navigateur :

```js
await fetch('/api/v1/scenes', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Textes',
    width: 64,
    height: 32,
    targetFps: 30,
    config: {
      version: 1,
      nodes: [
        { type: 'text', text: 'Cœur', x: 0, y: 0, color: '#40d0ff' },
        { type: 'text', text: 'Été à Nîmes', x: 64, y: 16, color: '#ffb020', scroll: { direction: 'left', speed: 20 } },
      ],
    },
  }),
}).then((response) => response.json())
```

Puis assigner la scène au device dans le dashboard. Il doit montrer « Cœur » en bleu clair, immobile en haut à gauche, et
« Été à Nîmes » en orange, qui entre par la droite, sort par la gauche et revient toutes les 6,5 s.

`PATCH /api/v1/scenes/<id>`, avec le même `config`, modifie une scène existante. Les champs sont décrits dans
[DATA-MODEL.md](../docs/DATA-MODEL.md#le-nœud-text).

Une scène dont le renderer ne sait pas dessiner le `config` est noire, et le journal affiche `scene refused` avec la raison.

## Frames envoyées

Chaque connexion reçoit d'abord une `FULL_FRAME`, puis la plus petite des deux frames, ou rien si l'image n'a pas changé
([arbitrage](../docs/PROTOCOL-DEVICE.md#arbitrage-full--delta)). Un texte fixe n'envoie
donc plus rien une fois affiché.

Mesure sur un tour complet de « Été à Nîmes », en `medium` à 20 pixels par seconde, seul sur une scène de 64×32 à 30 FPS :
129 images envoyées sur 195, de 503 octets en moyenne et 972 au plus au lieu de 6 153. Soit environ 10 000 octets par seconde,
au lieu de 184 590 avec une `FULL_FRAME` par image, hors en-têtes WebSocket et TCP.

Un firmware antérieur à la réception des `DELTA_FRAME` ferme la connexion à la première qu'il reçoit :
[le reflasher](../firmware/README.md#compiler-flasher-suivre).

## Code

| Dossier | Contenu |
|---------|---------|
| `cmd/renderer` | Configuration, serveur HTTP, enregistrement de l'état, arrêt |
| `internal/protocol` | Codec, testé contre les [vecteurs partagés](../protocol/vectors/README.md) |
| `internal/control` | Connexion à la plateforme : enveloppe, `renderer.hello`, `sync.full`, reconnexion. Testé avec les [exemples partagés](../protocol/control/README.md) |
| `internal/registry` | Devices et scènes reçus, et ce que chaque device doit afficher |
| `internal/state` | Le fichier d'état : registre et dernier contact |
| `internal/credential` | Lecture des tokens, vérification des empreintes scrypt |
| `internal/device` | Connexions des devices, leur bail, une boucle de rendu par scène affichée |
| `internal/scene` | Lecture du `config` d'une scène, dessin de ses textes, agrandissement. Contient les [polices](internal/scene/fonts/README.md) |
