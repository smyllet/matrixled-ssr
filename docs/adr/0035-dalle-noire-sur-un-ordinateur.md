# ADR-0035 — La dalle reste noire quand la carte est branchée à un ordinateur

**Statut** : Accepté — 2026-12-31

## Contexte

La configuration ([ADR-0034](0034-configuration-de-la-carte-par-usb.md)) et le flash demandent de brancher la carte à un
ordinateur. Quand la carte alimente aussi la dalle, l'image tire alors sur le port de cet ordinateur bien plus que ce qu'il
fournit ([HARDWARE.md](../HARDWARE.md#alimentation)).

La carte ne peut ni couper le 5 V de la dalle, ni savoir comment celle-ci est alimentée. Elle peut savoir qu'un ordinateur est
au bout du câble : lui seul énumère le périphérique USB, un chargeur ne le fait pas.

## Décision

**Dès que la carte détecte un ordinateur, la dalle est noire, et le reste jusqu'au redémarrage.** La carte attend le résultat
de cette détection avant d'allumer la dalle au démarrage. Le reste du firmware fonctionne normalement.

**Un environnement de compilation à part, `matrixportal_s3_panel_on`, lève cette règle** pour développer avec la dalle sur sa
propre alimentation. L'environnement par défaut l'applique.

## Alternatives écartées

**Ne rien faire, et compter sur l'interrupteur du fil 5 V.** L'interrupteur reste la consigne. Mais un oubli suffit à surcharger
le port, et la configuration par USB invite à brancher un ordinateur.

**Baisser la luminosité au lieu d'éteindre.** L'image resterait visible. Mais la consommation de la dalle n'a pas été mesurée, et
aucun niveau n'est donc sûr.

**Rallumer la dalle quand l'ordinateur disparaît.** Il n'y aurait pas à redémarrer. Mais un ordinateur en veille ressemble à un
ordinateur débranché, alors que son port alimente encore la carte.

## Conséquences

- **C'est une sécurité en cas d'oubli, pas une protection.** Elle n'agit ni pendant un flash, ni en mode bootloader, ni si
  l'ordinateur est éteint ou le câble sans fils de données : la carte le prend alors pour un chargeur.
- Le démarrage montre une dalle noire le temps de la détection.
- Voir la dalle et lire le journal série en même temps demande l'environnement `matrixportal_s3_panel_on`.
- Un chargeur trop faible n'est pas couvert : la carte ne peut pas connaître sa puissance.
