# ADR-0036 — La carte affiche elle-même ses erreurs, en pixels de couleur

**Statut** : Accepté — 2027-01-02. Pas encore implémenté.

## Contexte

Le renderer calcule toutes les images ([ADR-0001](0001-streaming-de-frames.md)). Quand la carte ne l'atteint pas, personne ne
peut afficher pourquoi. Le pixel de statut de la carte le dit déjà, mais il disparaît dans un boîtier.

## Décision

**Sans renderer, la carte dessine un code d'erreur sur la dalle.** La couleur et la position donnent la famille (WiFi,
plateforme, renderer, carte), le nombre de pixels donne l'erreur. Deux codes ne diffèrent jamais par leur seule couleur. Un code
tient sur 8×8 et ne dépend pas de la taille de la dalle.

**Après une coupure, la dernière image reste quelques secondes**, puis le code la remplace. Une coupure brève ne se voit pas.

C'est la seule image que le device produit, avec la mire de démarrage. La règle « le device ne décide rien » vaut pour tout le
reste.

## Alternatives écartées

**Un texte ou un QR code.** Ils s'expliquent seuls. Mais ils demandent une police ou un générateur dans le firmware, et ne
tiennent pas sur une petite dalle.

**La couleur seule.** Plus visible de loin. Mais des couleurs se confondent, pour un œil daltonien comme sur une dalle aux
canaux mal réglés.

**Un nombre unique pour chaque erreur, toutes familles confondues.** Il se lit dans tous les sens. Mais il faudrait compter
jusqu'à une dizaine de pixels.

**Garder la dernière image sans limite.** Rien à écrire. Mais une horloge figée donne une heure fausse, sans que rien ne le
signale.

## Conséquences

- La carte doit connaître sa dalle avant toute connexion ([ADR-0037](0037-configuration-declaree-au-dashboard.md)).
- [ADR-0001](0001-streaming-de-frames.md) reste en vigueur, sauf deux phrases : le device affiche désormais quelque chose sans
  renderer, et embarque le dessin de ces codes.
- **La dalle noire l'emporte** : sur un ordinateur, aucun code ne s'affiche ([ADR-0035](0035-dalle-noire-sur-un-ordinateur.md)).
- **Un appel réseau bloquant retarde le code.** La négociation TLS avec un renderer muet peut durer 120 s, pendant lesquelles
  l'image reste figée ([HARDWARE.md](../HARDWARE.md#tls)). Cette limite disparaît quand ces appels quittent la boucle
  principale ([#132](https://github.com/smyllet/matrixled-ssr/issues/132)).
- La carte ne connaît pas son orientation : sur un device posé à l'envers, les positions s'inversent. Le dessin doit porter un
  repère qui dit où est le haut.
- Le tableau des codes, le repère, la durée exacte, et ce que montrent un démarrage normal et un refus de la plateforme ou du renderer
  restent à spécifier avec l'implémentation.
- Une dalle qui n'est pas pilotée correctement n'affiche pas son code : le journal série reste nécessaire.
