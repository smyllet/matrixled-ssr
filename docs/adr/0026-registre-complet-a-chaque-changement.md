# ADR-0026 — Le registre complet à chaque changement

**Statut** : Accepté — 2026-12-29

## Contexte

[ADR-0007](0007-plan-de-controle-wss.md) laisse la resynchronisation à la charge du protocole de contrôle. La spec
prévoyait deux mécanismes : un registre complet (`sync.full`) ou un différentiel (`sync.delta`) à la connexion, selon un
`state_version` annoncé par le renderer, puis un événement par type de changement — `device.assigned`,
`device.unassigned`, `device.revoked`, `device.credential_rotated`, `scene.updated`, `config.updated`.

Elle ne disait ni où ce `state_version` est stocké, ni comment les événements fins le font avancer, ni ce que fait un
renderer qui en manque un. Ce sont les questions difficiles d'un tel protocole, et chaque événement ajoute un chemin
de code de chaque côté.

Or le renderer doit de toute façon savoir **comparer un registre complet à son état** : après une coupure, un device a pu
disparaître, changer de credential, de luminosité ou de scène.

## Décision

**Adonis envoie toujours le registre complet du renderer**, en réponse à `renderer.hello` et après chaque changement qui
le concerne. `sync.full` est le seul message d'Adonis vers le renderer.

**Le renderer déduit ce qui a changé** en comparant le registre reçu au sien, et applique la différence : fermer,
renvoyer `CONFIG`, changer de scène, ou rien.

`state_version`, `sync.delta` et les événements fins sont retirés du protocole. Les ADR
[0015](0015-bail-de-session-device.md), [0017](0017-rendu-mutualise.md) et
[0021](0021-credential-du-simulateur-par-rotation.md) les citent : leurs décisions tiennent, seul le message qui les
porte change.

## Alternatives écartées

**Des événements fins et un `state_version` par renderer.** Les messages seraient minimaux. Mais il faudrait un compteur
en base incrémenté dans la transaction de chaque changement, un historique pour calculer le différentiel, et la
comparaison complète en plus, pour les cas où le différentiel n'est pas calculable. À écrire quand la taille des
messages le justifiera.

**Le registre complet à la connexion, des événements ensuite, sans version.** Rien ne signale un événement perdu ou
appliqué dans le désordre : le renderer divergerait en silence jusqu'à la reconnexion suivante.

## Conséquences

- Un seul chemin d'application, donc un seul à tester. La reprise après une coupure et un changement de luminosité
  l'empruntent tous les deux.
- Un message perdu ne laisse pas de trace : le suivant porte tout l'état.
- Adonis envoie les registres d'un renderer **dans l'ordre où il les a lus**. Un registre lu avant un changement et
  envoyé après celui qui le contient ramènerait le renderer en arrière, sans rien pour le détecter.
- Le coût d'un changement croît avec le nombre de devices et la taille de leurs scènes. Il est négligeable pour un
  renderer auto-hébergé ; il se verra d'abord sur le renderer mutualisé, où un utilisateur qui déplace un curseur
  fait renvoyer les devices de tous les autres. Plusieurs changements rapprochés peuvent partir en un seul message.
- Réintroduire un différentiel est un ajout compatible : un renderer qui l'annonce dans son `hello` le reçoit, les
  autres gardent le registre complet.
