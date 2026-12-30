# ADR-0027 — Ce qui compte comme un contact, et où le renderer garde son état

**Statut** : Accepté — 2026-12-29

## Contexte

[ADR-0015](0015-bail-de-session-device.md) fait expirer le bail d'un device par absence de **contact réussi** avec la
plateforme, sans définir ce contact. [ADR-0008](0008-renderer-autonome.md) demande que le registre et la date du dernier
contact survivent à un redémarrage, sans dire où. Les deux tiennent ; cet ADR les précise.

## Décision

**Un contact est la preuve que la plateforme confirme le registre en service** : un `sync.full` appliqué, ou la réponse à
un ping sur une connexion dont le dernier `sync.full` reçu a été appliqué.

**Un bail dure au moins une minute.** Deux contacts peuvent être séparés de 50 s sur un lien sain ; un bail plus court
expirerait en boucle alors que la plateforme répond.

**Le renderer garde son état dans un seul fichier JSON**, remplacé en une fois par renommage : le dernier `sync.full`
appliqué, tel que reçu, et deux dates.

## Alternatives écartées

**Compter une connexion ouverte, ou tout ping répondu, comme un contact.** Plus simple. Mais un renderer qui rejette le
registre reçu garderait l'ancien et réarmerait ses baux sans fin, y compris celui d'un device que le nouveau registre
révoque : exactement le cas que le bail doit borner.

**Ne compter que les `sync.full`.** Adonis n'en envoie qu'après un changement
([ADR-0026](0026-registre-complet-a-chaque-changement.md)) : sept jours sans rien modifier éteindraient toutes les
dalles, plateforme joignable.

**Une base embarquée, comme SQLite.** Le renderer lit son état une fois, au démarrage, et le remplace toujours en entier :
ni requête, ni écriture partielle à protéger. Elle ajouterait une dépendance, ou CGO, pour rien.

## Conséquences

- Relire l'état passe par le même décodeur que recevoir un registre : un seul format à valider.
- Le fichier contient les empreintes des tokens, donc il est réservé à son propriétaire.
- Un `offlineGrace` de moins d'une minute est accepté par la plateforme, mais borne la révocation à une minute.
- À revoir si le renderer doit un jour garder un historique ou des données de scène volumineuses.
