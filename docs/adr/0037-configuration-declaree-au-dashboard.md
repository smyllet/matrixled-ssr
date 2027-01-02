# ADR-0037 — Le matériel se déclare dans le dashboard, la carte en garde une copie

**Statut** : Accepté — 2027-01-02. Pas encore implémenté : la dalle et les réglages sont compilés.

## Contexte

Le firmware doit servir plusieurs cartes, dalles et branchements. La plateforme a besoin de la géométrie pour calculer les
images. La carte en a besoin avant toute connexion, pour piloter la dalle et y afficher une erreur
([ADR-0036](0036-erreurs-en-pixels.md)).

## Décision

**Le matériel se déclare une seule fois, dans le dashboard** : carte, dalle, nombre de dalles, limite de courant, commandes
physiques. L'installation par USB en écrit une copie dans la carte, avec le WiFi, l'adresse de la plateforme et le token.

L'orientation se règle aussi dans le dashboard, mais la carte n'en a pas de copie : le renderer tourne l'image.

**Le dashboard fait foi.** La copie sert avant la connexion, puis suit les changements par le réseau.

## Alternatives écartées

**Tout compiler dans le firmware.** C'est l'état actuel. Il faudrait un binaire par montage et un outil de développement chez
chaque utilisateur.

**Ne garder la configuration que sur la plateforme.** Il n'y aurait aucune copie à tenir à jour. Mais une carte qui ne se
connecte pas ne saurait pas piloter sa dalle pour le dire.

**Configurer la carte seule, qui annonce ensuite son matériel.** Elle est la mieux placée pour le connaître. Mais une scène
se prépare avant le montage, et le simulateur n'a pas de carte.

## Conséquences

- Le bootstrap refuse aujourd'hui une géométrie différente de celle qui est compilée
  ([PROTOCOL-DEVICE.md](../PROTOCOL-DEVICE.md#bootstrap)), et ne transmet que la largeur, la hauteur et le nombre de dalles. Il
  devra porter le reste de la copie et la mettre à jour.
- Une carte connectée ne rappelle pas le bootstrap : le moyen de lui signaler un changement en cours de session reste à
  spécifier.
- Une mauvaise déclaration peut rendre la dalle illisible, ou empêcher la carte de démarrer. La correction doit rester possible
  par le réseau et par USB : après des démarrages ratés, la carte doit donc joindre le réseau sans piloter la dalle.
- [ADR-0009](0009-bootstrap-par-redirection.md) reste en vigueur, mais l'adresse de la plateforme et le token seront écrits par
  USB au lieu d'être compilés.
- La première version garde les réglages compilés. Cette décision s'applique avec
  [#111](https://github.com/smyllet/matrixled-ssr/issues/111).
