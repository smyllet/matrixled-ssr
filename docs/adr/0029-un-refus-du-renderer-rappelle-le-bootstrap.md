# ADR-0029 — Un refus du renderer rappelle le bootstrap au lieu d'arrêter le device

**Statut** : Accepté — 2026-12-30

## Contexte

Quand un device change de renderer, l'ancien ferme sa connexion avec `ERROR 0x09`, ou la refuse avec `ERROR 0x04` si le
device était hors ligne. Le device s'arrêtait alors, comme pour un token révoqué, jusqu'à ce que quelqu'un le redémarre.
[ADR-0009](0009-bootstrap-par-redirection.md) promet pourtant que réassigner un device est un simple changement de
configuration.

Ces deux codes ne disent pas pourquoi le device est refusé : le renderer ne connaît que ses propres devices. Seule la
plateforme distingue un device déplacé d'un token révoqué.

## Décision

**Sur `ERROR 0x04` ou `0x09`, le device rappelle le bootstrap à la tentative suivante**, après le retrait habituel. Seul
un `401` de la plateforme l'arrête.

- La plateforme peut redonner la même adresse : le device y retourne, avec le même retrait.
- Si elle est injoignable, il repart sur la dernière adresse connue, et rappelle le bootstrap à chaque tentative tant
  que le refus n'est pas levé.

**Sans refus, il le rappelle après 5 échecs d'affilée, puis tous les 5**, au cas où le renderer aurait changé d'adresse.

Les règles complètes sont dans [PROTOCOL-DEVICE.md](../PROTOCOL-DEVICE.md#reconnexion).

## Alternatives écartées

**Garder l'arrêt.** Un token refusé n'est jamais présenté deux fois. Mais chaque réassignation demande d'aller
redémarrer la dalle, alors que son token est bon.

**Rappeler la plateforme périodiquement, même connecté.** Un déplacement serait vu sans attendre un refus. Mais l'ancien
renderer le signale déjà en fermant la connexion. Ces appels chargeraient la plateforme sans rien apprendre, et l'appel
bloque l'affichage du firmware.

**Un nouveau code d'erreur « déplacé ».** Le device saurait quoi faire sans deviner. Mais le renderer ne sait pas si un
device absent de son registre est déplacé ou supprimé : il faudrait changer le plan de contrôle, le renderer et le
protocole. Et le device devrait de toute façon demander sa nouvelle adresse.

## Conséquences

- Un device révoqué ne s'arrête que si la plateforme répond. Tant qu'elle est injoignable, il présente son token refusé
  à son dernier renderer, toutes les 24 à 30 s une fois le retrait à son maximum.
- [ADR-0021](0021-credential-du-simulateur-par-rotation.md) reste en vigueur, sauf une phrase : elle réservait au
  simulateur le droit de rejouer un credential refusé. Un firmware le fait aussi désormais, après avoir interrogé la
  plateforme. Le simulateur ne change pas.
- [ADR-0009](0009-bootstrap-par-redirection.md) reste en vigueur : le bootstrap au démarrage est complété, pas remplacé.
- Seule une session stable remet le retrait à 1 s, pas une réponse de la plateforme. Sinon, un renderer qui refuse un
  device que la plateforme lui attribue serait rappelé chaque seconde.
