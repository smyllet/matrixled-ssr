# ADR-0036 — La carte affiche elle-même ses erreurs, en pixels de couleur

**Statut** : Accepté — 2027-01-02. Pas encore implémenté.

## Contexte

Le renderer calcule toutes les images ([ADR-0001](0001-streaming-de-frames.md)). Quand la carte ne l'atteint pas, personne ne
peut afficher pourquoi. Le pixel de statut de la carte le dit déjà, mais il disparaît dans un boîtier.

## Décision

**Sans renderer, la carte dessine un code d'erreur sur la dalle.** La couleur donne la famille (WiFi, plateforme, renderer,
carte), le nombre de pixels donne l'erreur. Il tient sur 8×8 et ne dépend pas de la taille de la dalle.

**Après une coupure, la dernière image reste quelques secondes**, puis le code la remplace. Une coupure brève ne se voit pas.

C'est la seule image que le device produit, avec la mire de démarrage. La règle « le device ne décide rien » vaut pour tout le
reste.

## Alternatives écartées

**Un texte ou un QR code.** Ils s'expliquent seuls. Mais ils demandent une police ou un générateur dans le firmware, et ne
tiennent pas sur une petite dalle.

**La couleur seule.** Plus visible de loin. Mais des couleurs se confondent, pour un œil daltonien comme sur une dalle aux
canaux mal réglés.

**Garder la dernière image sans limite.** Rien à écrire. Mais une horloge figée donne une heure fausse, sans que rien ne le
signale.

## Conséquences

- La carte doit connaître sa dalle avant toute connexion ([ADR-0037](0037-configuration-declaree-au-dashboard.md)).
- Le tableau des codes et la durée exacte restent à spécifier avec l'implémentation.
- Une dalle qui n'est pas pilotée correctement n'affiche pas son code : le journal série reste nécessaire.
