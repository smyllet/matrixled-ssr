# Renderer

Calcule les images et les envoie aux devices par le [protocole device](../docs/PROTOCOL-DEVICE.md). Il apprend de la
plateforme, par le [protocole de contrôle](../docs/PROTOCOL-CONTROL.md), quels devices servir et quelles scènes ils
affichent.

Il est **incomplet** : toute scène affiche la même mire animée, à sa géométrie et à sa cadence, quel que soit son
contenu. Il n'envoie que des `FULL_FRAME`, ne remonte ni état ni métriques, et ne garde le registre qu'en mémoire :
redémarré pendant une panne de la plateforme, il ne sert rien avant de l'avoir jointe. Il ignore aussi `offline_grace` :
pendant une panne, un device supprimé ou dont le token a été renouvelé reste servi sans limite de durée.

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

Pour une dalle du réseau local :

```bash
RENDERER_LISTEN_ADDR=0.0.0.0:8889 RENDERER_ENDPOINTS=ws://192.168.1.10:8889/ \
RENDERER_PLATFORM_URL=http://localhost:3333 RENDERER_TOKEN=mxr_… go run ./cmd/renderer
```

Le device se connecte à la racine, `ws://127.0.0.1:8889/`. La connexion n'est pas chiffrée : le token circule en
clair. Tant qu'aucun registre n'a été reçu, la connexion est refusée par une réponse HTTP `503`, que le device réessaie.
Pour voir l'image sans matériel, voir le
[simulateur](../docs/SIMULATOR.md#lancer-le-renderer-et-le-simulateur). `Ctrl+C` ou `SIGTERM` ferme les connexions et arrête le programme.

## Quand la plateforme ne répond pas

Le renderer se reconnecte après 1, 2, 4, 8, 16 puis 24 s, délais allongés d'une part aléatoire d'un quart au plus, et
continue de servir ses devices. Un refus définitif (token inconnu ou révoqué, `renderer.hello` refusé, connexion
remplacée par une plus récente) arrête les essais. La cause est dans le journal. S'il n'a jamais reçu de registre, le
programme s'arrête en erreur.

## Ce que la scène doit montrer

Un F orange, à la taille de la scène, qui traverse la dalle de gauche à droite, à l'endroit. Les coins sont rouge en haut à gauche, vert en
haut à droite, bleu en bas à gauche, blanc en bas à droite. Le fond rougit vers la droite et bleuit vers le bas. Un device
sans scène est noir.

## Code

| Dossier | Contenu |
|---------|---------|
| `cmd/renderer` | Configuration, serveur HTTP, arrêt |
| `internal/protocol` | Codec, testé contre les [vecteurs partagés](../protocol/vectors/README.md) |
| `internal/control` | Connexion à la plateforme : enveloppe, `renderer.hello`, `sync.full`, reconnexion. Testé avec les [exemples partagés](../protocol/control/README.md) |
| `internal/registry` | Devices et scènes reçus, et ce que chaque device doit afficher |
| `internal/credential` | Lecture des tokens, vérification des empreintes scrypt |
| `internal/device` | Connexions des devices, une boucle de rendu par scène affichée |
| `internal/scene` | La mire, et son agrandissement |
