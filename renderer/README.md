# Renderer

Calcule les images et les envoie au device par le [protocole device](../docs/PROTOCOL-DEVICE.md).

Il est **minimal** : une seule scène animée 64×32, codée en dur, à 30 FPS, pour un seul device dont le token vient
de la configuration locale. Il ne se connecte pas à la plateforme et n'envoie que des `FULL_FRAME`.

## Lancer

Prérequis : la version de Go indiquée dans `go.mod`.

```bash
RENDERER_DEVICE_TOKEN=mxd_dev go run ./cmd/renderer
```

| Variable | Défaut | Contenu |
|----------|--------|---------|
| `RENDERER_DEVICE_TOKEN` | — (obligatoire) | Token que le device présente dans `DEVICE_HELLO`, 255 octets au plus |
| `RENDERER_LISTEN_ADDR` | `127.0.0.1:8889` | Adresse d'écoute. `0.0.0.0:8889` ouvre le renderer au réseau local |

Le device se connecte à la racine, `ws://127.0.0.1:8889/`. La connexion n'est pas chiffrée : le token circule en
clair. Pour voir l'image sans matériel, voir le
[simulateur](../docs/SIMULATOR.md#lancer-le-renderer-et-le-simulateur). `Ctrl+C` ou `SIGTERM` ferme les connexions et arrête le programme.

## Ce que la scène doit montrer

Un F orange qui traverse la dalle de gauche à droite, à l'endroit. Les coins sont rouge en haut à gauche, vert en
haut à droite, bleu en bas à gauche, blanc en bas à droite. Le fond rougit vers la droite et bleuit vers le bas.

## Code

| Dossier | Contenu |
|---------|---------|
| `cmd/renderer` | Configuration, serveur HTTP, arrêt |
| `internal/protocol` | Codec, testé contre les [vecteurs partagés](../protocol/vectors/README.md) |
| `internal/device` | Boucle de rendu et connexions du device |
| `internal/scene` | La scène |
