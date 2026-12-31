# ADR-0034 — La webapp et le renderer ont chacun leur version

**Statut** : Accepté — 2026-12-31. Remplace le numéro commun d'[ADR-0033](0033-images-publiees-par-la-ci.md), dont le reste
s'applique.

## Contexte

[ADR-0033](0033-images-publiees-par-la-ci.md) publie la webapp et le renderer sous un même numéro. Quand un seul des deux
change, l'autre reçoit une release vide. Le firmware aura lui aussi son propre rythme. Aucune release n'existe encore : le
schéma peut changer sans rien casser.

## Décision

**Chaque composant a sa version, posée par son propre tag git** sur un commit de `main`, à partir de `0.1.0`. Une release ne
construit, ne tague et ne publie que son image.

| Tag git | Image | Tags fixes | Tags mobiles |
|---------|-------|------------|--------------|
| `webapp-vX.Y.Z` | webapp | `X.Y.Z` | `X.Y`, `X` (sauf la majeure 0), `latest` |
| `renderer-vX.Y.Z` | renderer | `X.Y.Z` | `X.Y`, `X` (sauf la majeure 0), `latest` |
| `webapp-vX.Y.Z-rc.1`, `renderer-vX.Y.Z-rc.1` | celle du composant | `X.Y.Z-rc.1` | aucun |

Les tags mobiles d'un composant ne dépendent que de ses propres versions. Un push sur `main` publie toujours les deux images,
en `main` et `sha-…`. `firmware-v…` est réservé, sans workflow : l'image du firmware contient encore des secrets.

**La dernière webapp marche avec le dernier renderer.** C'est la seule combinaison garantie, dans la limite de ce que voit le
smoke test :

- une release est essayée avec le `latest` de l'autre composant ou, s'il n'a pas encore de release stable, avec son image du
  même commit ;
- une pull request essaie en plus chaque composant qu'elle modifie avec le `latest` de l'autre. Un changement dans `docker/`
  essaie les deux.

**Une rupture de contrat se fait donc en deux temps** : accepter l'ancien et le nouveau, publier, puis retirer l'ancien. Il
n'y a pas de contournement.

**Une seule release à la fois, tous composants confondus.** Deux releases simultanées seraient chacune essayées avec
l'ancienne version de l'autre, et leur combinaison ne le serait jamais. Les suivantes attendent leur tour.

**Le renderer annonce à la plateforme la version de son image**, inscrite au build : `X.Y.Z`, `sha-…`, ou `dev` pour un build
local.

## Alternatives écartées

**Garder un numéro commun.** Un seul numéro dit ce qui va ensemble. Mais il publie des releases vides, et imposerait son rythme
au firmware.

**Un tableau de compatibilité tenu à la main.** Il couvrirait aussi les anciennes versions. Mais rien ne vérifierait qu'il
est à jour, et chaque ligne demanderait un essai.

**La compatibilité par version de contrat.** Deux composants s'accorderaient s'ils annoncent le même numéro de contrat. Mais il
faudrait penser à l'augmenter, et un numéro égal ne prouve pas que les deux marchent ensemble. L'essai le montre.

**Une pull request de release automatique**, à la manière de release-please. Elle choisirait la version et tiendrait un
changelog. Mais c'est un outil et des droits d'écriture de plus, pour remplacer un `git tag`.

**Des tags `renderer/vX.Y.Z`**, la convention de Go pour un module dans un sous-dossier. Elle ne sert qu'à importer le module,
et le renderer est un programme. La barre oblique compliquerait aussi les adresses qui contiennent le tag.

## Conséquences

- Une ancienne version d'un composant n'est pas garantie avec la dernière de l'autre.
- Quand la webapp emploie une nouveauté que le renderer doit connaître, le renderer est publié d'abord. Le smoke test ne
  voit pas tous ces cas.
- Une release relancée depuis un job en échec est refusée si l'autre composant a été publié entre-temps : il faut alors
  relancer tous les jobs, pour refaire l'essai.
- Le fichier Compose est commun : celui à installer est au tag de la release la plus récente, que GitHub marque « Latest ».
- Les images doivent être publiques : une pull request venue d'un fork les lit sans secret.

La procédure est dans [DEPLOYMENT.md](../DEPLOYMENT.md#publier-une-release).
