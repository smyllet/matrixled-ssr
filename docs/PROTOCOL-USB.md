# Configuration par USB

> **Pas encore implémenté** : [#111](https://github.com/smyllet/matrixled-ssr/issues/111). D'ici là, les réglages sont compilés
> dans le firmware ([firmware/README.md](../firmware/README.md#configurer)).
>
> Décisions associées : [ADR-0034](adr/0034-configuration-de-la-carte-par-usb.md) (USB depuis le dashboard),
> [ADR-0035](adr/0035-dalle-noire-sur-un-ordinateur.md) (dalle noire sur un ordinateur).

Ce document spécifie les échanges entre le **dashboard** et une **carte** branchée en USB, et le parcours de configuration.

## Réglages

| Réglage | Contenu accepté |
|---------|-----------------|
| `ssid` | Nom du réseau, de 1 à 32 octets en UTF-8 |
| `password` | Vide pour un réseau ouvert, sinon 8 à 63 caractères ASCII imprimables |
| `platformUrl` | `http://` ou `https://`, un hôte, un port facultatif, sans chemin, 255 caractères au plus |
| `token` | Token de device ([DATA-MODEL.md](DATA-MODEL.md#credentials)) |

- **La carte les garde en flash, dans une seule entrée NVS** : une coupure pendant l'écriture laisse les anciens ou les nouveaux,
  jamais un mélange. Ils survivent à un redémarrage et à un flash du firmware, pas à un effacement complet de la flash.
- **Une carte est configurée quand elle a les quatre réglages.** Une entrée absente, corrompue ou d'un format inconnu donne une
  carte sans réglages : elle n'essaie aucune connexion et attend l'USB.
- **Rien d'autre qu'un `save` ne les modifie.** Un réseau en panne, une plateforme injoignable ou un token refusé ne les
  effacent pas, et ne changent pas le fonctionnement de la carte.
- **Le mot de passe et le token ne sortent jamais de la carte par l'USB**, ni dans une réponse, ni dans le journal, ni dans une
  erreur. Du token, seul le préfixe public est donné.

## Transport

Le port série USB de la carte, le même que celui du journal. Le dashboard l'ouvre par l'API Web Serial, en ne proposant que
les ports du fabricant Adafruit (`0x239A`).

Chaque message tient sur **une ligne** : le caractère `@`, un objet JSON en UTF-8, puis `\n`. Un `\r` avant le `\n` est ignoré.

```
@{"id":1,"cmd":"info"}
[wifi] Connecting to "my-network"
@{"id":1,"ok":true,"result":{…}}
```

- **Une ligne qui ne commence pas par `@` appartient au journal.** Le dashboard l'ignore, de même que la carte. Le firmware
  n'écrit jamais au journal une ligne qui commence par `@`, et ne coupe pas une ligne par une autre.
- Une ligne fait **2 048 octets** au plus, `@` compris et `\n` non compris, dans les deux sens. La carte jette une ligne plus
  longue jusqu'au `\n` suivant, puis répond `bad_request`.
- **Le tampon de réception de la carte fait 4 096 octets au moins** : elle ne lit pas l'USB pendant une opération réseau, et
  l'USB perd sans erreur ce qui dépasse. Celui du framework, de 256 octets, ne suffit pas.
- À l'ouverture du port, le dashboard envoie d'abord un `\n`, qui termine une commande restée coupée. Une fin de ligne reçue à
  ce moment ne commence pas par `@` ou n'est pas du JSON valide : il l'ignore.
- Le dashboard laisse le signal **DTR actif** : sans lui, le pilote USB de la carte n'écrit rien, sans erreur.
- **Ouvrir ou fermer le port ne redémarre pas la carte.** C'est à vérifier sur la carte : le pilote USB du framework la redémarre
  sur certaines suites des signaux DTR et RTS, dont se sert le flash.

## Commandes

Le dashboard demande, la carte répond. Elle n'envoie jamais de message d'elle-même.

- `id` est un entier de 0 à 2³¹ − 1 choisi par le dashboard, et recopié dans la réponse.
- Le dashboard n'envoie une commande qu'après la réponse à la précédente, ou son délai. Il ignore une réponse dont l'`id`
  n'est pas celui qu'il attend.
- Une commande renvoyée faute de réponse garde son `id` : la première réponse suffit, les suivantes sont ignorées.
- Un champ inconnu est ignoré, dans les deux sens.
- **Après chaque réponse, la carte attend 3 s avant de commencer d'elle-même une opération réseau**, pour pouvoir lire la commande
  suivante. Une commande reçue s'exécute aussitôt, et une connexion déjà établie continue.

Réponse à une commande exécutée, puis à une commande refusée :

```jsonc
{ "id": 1, "ok": true, "result": { … } }
{ "id": 1, "ok": false, "error": "invalid_settings", "field": "platformUrl" }
```

| `error` | Cause |
|---------|-------|
| `bad_request` | JSON invalide, ligne trop longue, champ absent ou du mauvais type. `id` vaut `null` s'il n'a pas pu être lu |
| `unknown_command` | `cmd` inconnu |
| `invalid_settings` | Réglage refusé, ou manquant dans le résultat final. `field` donne son nom |
| `scan_failed` | La recherche des réseaux n'a pas abouti |
| `write_failed` | La flash n'a pas pu être écrite. Les anciens réglages restent en place |

### `info`

```jsonc
@{ "id": 1, "cmd": "info" }

{
  "protocol": 1,
  "firmware": "0.2",
  "panel": { "width": 64, "height": 32 },
  "settings": {
    "ssid": "my-network",
    "platformUrl": "https://matrixled.example.com",
    "tokenPrefix": "71ce04ba82df"
  }
}
```

`settings` vaut `null` sur une carte sans réglages. `tokenPrefix` est la partie centrale du token, celle que l'API donne pour
un device.

`protocol` change quand un ancien dashboard ne saurait plus parler à la carte. Le dashboard s'arrête sur une valeur qu'il ne
connaît pas, et le dit.

### `scan`

```jsonc
@{ "id": 2, "cmd": "scan" }

{ "networks": [{ "ssid": "my-network", "rssi": -52, "secure": true }] }
```

Les réseaux que la carte capte, donc en 2,4 GHz seulement : un par nom, avec son signal le plus fort, du plus fort au plus
faible, 20 au plus, et moins si la ligne dépasserait 2 048 octets. Un réseau caché, ou dont le nom n'est pas en UTF-8 ou contient
un caractère de contrôle, n'y figure pas.

La carte abandonne une tentative de connexion au WiFi en cours, qui empêcherait la recherche, et la reprend ensuite.

### `test`

```jsonc
@{ "id": 3, "cmd": "test", "settings": { "ssid": "my-network", "password": "…", "token": "" } }

{ "wifi": "ok", "platform": "ok" }
```

La carte se connecte au réseau, puis appelle le [bootstrap](PROTOCOL-DEVICE.md#bootstrap) de la plateforme. **Elle
n'enregistre rien**, et ne touche pas au cache du bootstrap.

- `settings` est toujours présent. Vide (`{}`), il essaie les réglages enregistrés.
- Un réglage absent prend sa valeur enregistrée. S'il n'y en a pas, la réponse est `invalid_settings`.
- Un `ssid` différent de celui enregistré exige `password` : l'ancien mot de passe n'est jamais essayé sur un autre réseau.
- **`"token": ""` essaie la plateforme sans token.** C'est ce que fait le dashboard avant d'en régénérer un. La plateforme répond
  alors `401`, ce qui suffit à montrer qu'elle est joignable.

| `wifi` | Sens |
|--------|------|
| `ok` | Connecté |
| `not_found` | Réseau introuvable, ou en 5 GHz |
| `failed` | Pas de connexion en 15 s, par exemple avec un mauvais mot de passe |

| `platform` | Sens |
|------------|------|
| `ok` | `200` avec un corps de la forme d'un bootstrap, ou `401` sans token |
| `token_refused` | `401` avec un token |
| `unreachable` | Aucune réponse HTTP : adresse, réseau, pare-feu ou certificat |
| `unexpected` | Toute autre réponse : ce n'est sans doute pas la plateforme |
| `skipped` | Le WiFi n'a pas marché |

`ok` ne dit pas que le device affichera une image : `renderer_urls` peut être vide, et `panel` différer de la dalle.

L'essai interrompt la connexion au renderer. Quel que soit son résultat, la carte répond, puis revient à ses réglages
enregistrés.

### `save`

```jsonc
@{ "id": 4, "cmd": "save", "settings": { "ssid": "my-network", "password": "…", "platformUrl": "https://…", "token": "mxd_…" } }

{}
```

Mêmes règles que `test` pour un réglage absent et pour le mot de passe. Un `token` vide est refusé : `invalid_settings`.

La carte contrôle tout, écrit, répond, puis se reconnecte avec les nouveaux réglages. **Elle ne redémarre pas** : le port
disparaîtrait sous le dashboard. Elle repart pourtant **comme après un redémarrage** : elle oublie les adresses de renderer en
mémoire, les délais de retrait et un arrêt par `401`, puis rappelle le bootstrap. Son cache suit les règles habituelles : il est
ignoré si l'adresse de la plateforme ou le token a changé.

### Délais

La carte traite une commande à la fois, et ne lit pas l'USB pendant une opération réseau. Elle peut donc mettre du temps à
répondre quand elle cherche sa plateforme ou son renderer.

| Commande | Le dashboard attend |
|----------|---------------------|
| `info` | 5 s, puis la renvoie, pendant 40 s en tout |
| `scan` | 40 s |
| `test` | 90 s |
| `save` | 40 s |

Une négociation TLS avec un renderer muet peut bloquer la carte plus longtemps ([HARDWARE.md](HARDWARE.md#tls)). Le dashboard
propose alors de réessayer, et d'appuyer sur RESET si rien ne change.

## Parcours dans le dashboard

L'action **« Configurer par USB »** figure dans le menu de chaque device `kind = hardware`, et à la fin de sa création, à côté de
son token.

Elle reste visible quand le navigateur ne la permet pas, et dit pourquoi : page qui n'est ni en `https://` ni sur `localhost`,
ou navigateur sans Web Serial. Le dashboard le constate par `isSecureContext` et `navigator.serial`, jamais par le nom du
navigateur.

1. **Brancher.** Le dashboard rappelle d'ouvrir l'interrupteur du fil 5 V de la dalle, si la carte l'alimente
   ([HARDWARE.md](HARDWARE.md#brancher-un-ordinateur)). L'utilisateur choisit le port, puis le dashboard envoie `info`.
2. **Régler.** Le réseau se choisit dans la liste de `scan`, ou se saisit à la main. Sur le réseau déjà enregistré, un mot de passe
   laissé vide est gardé, et une case dit que le réseau est ouvert. L'adresse de la plateforme est préremplie.
3. **Essayer.** Le dashboard envoie `test`. En cas d'échec, il dit quoi corriger, et propose « Enregistrer quand même ».
4. **Enregistrer.** Le dashboard obtient un token s'il en faut un, envoie `save`, puis aussitôt un `test` avec
   `settings` vide, qui essaie ce que la carte a enregistré. Il affiche le résultat.

### Adresse de la plateforme

Le champ prend l'origine de la page. Si elle désigne l'ordinateur lui-même (`localhost`, `127.0.0.0/8`, `[::1]`), elle ne
marcherait pas depuis la carte : le champ prend l'adresse enregistrée sur la carte, ou reste vide, et demande l'adresse de
l'ordinateur sur le réseau local. Une telle adresse est refusée si elle est saisie.

### Token

| Situation | Token envoyé |
|-----------|--------------|
| Le device vient d'être créé | Celui que la création a rendu |
| `tokenPrefix` de la carte égal à celui du device | Aucun, la carte garde le sien |
| Tout autre cas, ou régénération demandée par l'utilisateur | Un nouveau, par `POST /api/v1/devices/:id/credential` |

- **La régénération vient après l'essai**, juste avant `save` : un mauvais mot de passe WiFi n'invalide aucun token.
- **L'utilisateur la confirme**, prévenu que l'ancien token cesse de marcher, sur cette carte ou sur une autre
  ([ADR-0021](adr/0021-credential-du-simulateur-par-rotation.md)).
- Si le renderer est hors ligne, la plateforme la refuse (`E_RENDERER_OFFLINE`). **Rien n'est alors enregistré sur la carte**, et
  le dashboard explique quoi faire.
- Si `save` échoue après elle, par exemple parce que le câble est débranché, le dashboard garde le nouveau token en mémoire et le
  réemploie à l'essai suivant. S'il est fermé entre-temps, la prochaine configuration en régénère un : le préfixe de la carte
  ne correspond plus.
- Si l'essai répond `token_refused` alors que les préfixes sont égaux, le dashboard propose de régénérer.

### Avertissements

Ils n'empêchent pas de continuer :

- le préfixe du token de la carte est celui d'un autre device de l'utilisateur : le dashboard le nomme, et dit que la carte ne le
  sera plus ;
- ce préfixe n'est celui d'aucun de ses devices : le dashboard dit seulement que la carte porte un token qu'il ne connaît pas,
  peut-être un ancien token de ce device ;
- la dalle annoncée par la carte n'a pas la taille du device : il n'affichera rien.
