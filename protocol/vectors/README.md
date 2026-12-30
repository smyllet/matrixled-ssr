# Vecteurs de test du protocole device

Communs à toutes les implémentations du protocole ([ADR-0025](../../docs/adr/0025-un-seul-depot.md)). La référence
reste [PROTOCOL-DEVICE.md](../../docs/PROTOCOL-DEVICE.md) : un vecteur qui la contredit est faux.

Un fichier par type de message : `device_hello.json`, `config.json`, `full_frame.json`,
`delta_frame.json`, `error.json`. `STATUS_UPDATE` n'en a pas encore.

## Format

```jsonc
{
  "message": "DEVICE_HELLO",
  "vectors": [
    { "name": "…", "hex": "0101…", "fields": { … } },       // accepté
    { "name": "…", "hex": "0102…", "reject": "wrong_size" } // rejeté
  ]
}
```

| Clé | Contenu |
|-----|---------|
| `name` | Unique dans le fichier, à reprendre dans le titre du test |
| `hex` | Le message entier en hexadécimal minuscule. Une chaîne vide est un message de zéro octet |
| `fields` | Les champs attendus après décodage. Exclut `reject` |
| `reject` | Le motif de rejet attendu. Exclut `fields` |
| `negotiated` | `FULL_FRAME` et `DELTA_FRAME` seulement, toujours présent : `width` et `height` reçus dans `CONFIG` |

Un vecteur à `fields` se lit dans les deux sens : décoder `hex` donne `fields`, encoder `fields` redonne `hex` à
l'octet près. Un vecteur à `reject` ne sert qu'au décodage.

Une implémentation ne teste que les sens qu'elle utilise : le simulateur encode `DEVICE_HELLO` et décode les
autres, il n'a donc pas à passer les rejets de `device_hello.json`.

## Champs

Ils portent les noms de la spec. Le type et les longueurs (`token_len`, `msg_len`, `count`) n'y figurent pas : ils se
déduisent. Tous sont des nombres entiers, sauf :

- `token` et `message`, des chaînes. `msg_len` compte les **octets** UTF-8, pas les caractères ;
- `pixels`, un tableau de lignes de pixels : `pixels[y][x]` vaut `[r, g, b]` ;
- `entries`, le tableau des entrées de `DELTA_FRAME` dans l'ordre du message : `{ "index", "r", "g", "b" }`.

`sequence` couvre tout l'intervalle d'un `u32`, jusqu'à 4 294 967 295.

## Motifs de rejet

Le décodeur est celui du type attendu. Il contrôle **dans cet ordre** et rend le premier motif rencontré :

| Ordre | Motif | Condition |
|-------|-------|-----------|
| 1 | `wrong_size` | Le message est vide |
| 2 | `wrong_type` | Le premier octet n'est pas le code du message attendu |
| 3 | `unsupported_version` | `DEVICE_HELLO` et `CONFIG` : `protocol_version`, s'il est présent, ne vaut pas 1 |
| 4 | `wrong_size` | La taille ne correspond pas à la formule du type, en-tête incomplet compris |
| 5 | `geometry_mismatch` | `FULL_FRAME` : `width` ou `height` diffère de `negotiated`. `DELTA_FRAME` : un `index` vaut `width × height` ou plus |
| 5 | `invalid_value` | `CONFIG` : `target_fps` hors de 1 à 60. `ERROR` : `code` nul |

La version passe avant la taille : une autre version peut avoir une autre disposition, et doit être refusée comme
telle plutôt que comme un message malformé.

Les autres valeurs passent telles quelles, même inconnues : `panel_type`, bits de `flags`, `code` d'erreur non
nul.
