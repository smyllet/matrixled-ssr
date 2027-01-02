# ADR-0035 — La dalle reste noire quand la carte est branchée à un ordinateur

**Statut** : Accepté — 2027-01-02. Pas encore implémenté.

## Contexte

Le flash demande de brancher la carte à un ordinateur. Quand la carte alimente aussi la dalle, l'image tire alors sur le port de
cet ordinateur bien plus que ce qu'il fournit ([HARDWARE.md](../HARDWARE.md#alimentation)).

La carte ne peut ni couper le 5 V de la dalle, ni savoir comment celle-ci est alimentée. Elle peut savoir qu'un ordinateur est
au bout du câble : lui seul énumère le périphérique USB, un chargeur ne le fait pas.

## Décision

**Dès que la carte détecte un ordinateur, la dalle est noire, et le reste jusqu'au redémarrage.** La carte attend le résultat
de cette détection avant d'allumer la dalle au démarrage. Le reste du firmware fonctionne normalement.

**Un environnement de compilation à part lève cette règle**, pour développer avec la dalle sur sa propre alimentation.
L'environnement par défaut l'applique.

**Le boîtier n'a pas d'interrupteur.**

## Alternatives écartées

**Un interrupteur sur le fil 5 V de la dalle.** Il agirait même pendant un flash. Mais sur un appareil électrique, on attend
d'un interrupteur qu'il coupe tout, et un oubli suffit à surcharger le port.

**Baisser la luminosité au lieu d'éteindre.** L'image resterait visible. Mais la consommation de la dalle n'a pas été mesurée, et
aucun niveau n'est donc sûr.

**Rallumer la dalle quand l'ordinateur disparaît.** Il n'y aurait pas à redémarrer. Mais un ordinateur en veille ressemble à un
ordinateur débranché, alors que son port alimente encore la carte.

## Conséquences

- **C'est une sécurité en cas d'oubli, pas une protection.** Elle n'agit ni pendant un flash, ni en mode bootloader, ni si
  l'ordinateur est éteint ou le câble sans fils de données : la carte le prend alors pour un chargeur.
- **Un chargeur ne s'annonce pas** : la carte conclut à un chargeur après un délai sans réponse. Un ordinateur plus lent à
  répondre voit la dalle s'allumer, puis s'éteindre. Un ordinateur qui refuse le périphérique peut ne jamais être détecté.
- **La carte doit avoir un port USB relié à l'ESP32-S3**, comme la MatrixPortal S3. Derrière un convertisseur USB-série, elle ne
  voit pas l'ordinateur : une telle carte n'a pas cette sécurité.
- **À mesurer** : le courant d'une dalle noire, puis pendant un flash. D'ici là, débrancher la dalle avant de relier la carte à
  un ordinateur. Si la mesure dépasse ce que fournit un port, cette consigne reste.
- Le démarrage montre une dalle noire le temps de la détection.
- Un chargeur trop faible n'est pas couvert : la carte ne peut pas connaître sa puissance.
