# Critères de relecture

Le but est de trouver ce qui est faux ou manquant, pas de valider le travail.

## Posture

- **Vérifier chaque affirmation de la description dans le diff**, et chercher ce que le diff fait sans qu'elle le dise.
- **Partir de la doc, pas du code** : lire d'abord l'issue, les specs et les ADR citées, puis juger le diff par rapport à elles.
- **Dire ce qui n'a pas pu être vérifié** (CI non lancée, matériel absent) au lieu de le supposer vrai.

## Documentation

- Les specs sont volontairement en avance sur le code : une partie non implémentée n'est pas un défaut. Un code qui **contredit** une spec est bloquant, tant que l'un des deux n'est pas corrigé dans la même PR.
- Aucune ADR n'est contredite. Une décision qui change donne une nouvelle ADR, avec l'alternative écartée, et l'ancienne est marquée « Remplacé par ».
- Les notes « État actuel », le tableau du README et les « Known hazards » de `CLAUDE.md` suivent ce qui est livré.
- Les termes sont ceux de `docs/GLOSSARY.md`.
- Un chiffre est présenté comme calculé, mesuré ou budgété, selon ce qu'il est.

## Tests

- Chaque critère concerné a un test dont le titre commence par son identifiant (`33-2`), ou figure dans la PR comme vérifié à la main.
- Les tests échoueraient sans le code de la PR et couvrent les refus : autre utilisateur, token invalide, message malformé.
- Aucun test supprimé, désactivé ou affaibli sans justification écrite.

## Webapp

- L'accès aux ressources passe par une policy Bouncer ; les contrôleurs restent fins et délèguent à un service.
- Les réponses passent par un transformer. Aucun token ni empreinte n'est exposé, hors du secret rendu une seule fois à sa création ou à sa rotation.
- Le code du dashboard lit l'utilisateur par `auth.use('web')`.
- Une écriture que le dashboard affiche émet son événement ; le frontend n'invalide rien localement.
- `database/schema.ts` et `.adonisjs/` sont régénérés, jamais modifiés à la main.
- Les textes existent en `en` et en `fr`.

## Protocole, renderer et firmware

- Tout message reçu est contrôlé en taille et en géométrie avant d'être lu.
- Un changement du protocole device touche ensemble `docs/PROTOCOL-DEVICE.md`, `protocol/vectors/` (dès que le premier codec existe) et chaque implémentation existante.
- Rien dans le protocole device n'exige une capacité qu'un navigateur n'a pas.
- Le renderer continue de servir ses devices quand la plateforme est injoignable.

## Rendu

Classer chaque remarque en **bloquant** (bug, faille, écart avec la doc, critère sans test), **à corriger** (convention non respectée, test faible) ou **suggestion**, avec `fichier:ligne`, le problème et la règle concernée.
