# ADR-0033 — Les images de production sont construites et essayées par la CI, puis publiées sur GHCR

**Statut** : Accepté — 2026-12-30. La règle qui publie les deux images sous un même numéro, avec un tag git `vX.Y.Z`, est
remplacée par [ADR-0034](0034-une-version-par-composant.md) ; le reste s'applique.

## Contexte

La production ([ADR-0032](0032-deux-domaines-derriere-un-traefik-existant.md)) demande une image de la webapp et une du
renderer. Le serveur les lance sans clone du dépôt, et peut être en amd64 ou en arm64.

## Décision

**GitHub Actions construit les deux images et les publie sur GHCR**, sous le même tag : elles viennent du même commit et se
déploient ensemble.

**Aucun tag ne désigne une image avant son essai.** Les images sont poussées sans tag, `docker/smoke_test.sh` essaie ces
digests précis sur une machine amd64 et une arm64, puis les tags sont posés.

| Origine | Tags fixes | Tags mobiles |
|---------|------------|--------------|
| Push sur `main` | `sha-<7 caractères>` | `main` |
| Tag git `vX.Y.Z` sur un commit de `main` | `X.Y.Z` | `X.Y`, `X` (sauf la majeure 0), `latest` |
| Tag git `vX.Y.Z-rc.1` | `X.Y.Z-rc.1` | aucun |

**Un tag fixe n'est ni reconstruit ni déplacé. Un tag mobile ne recule jamais** : si la publication de `1.0.1` aboutit après
celle de `1.1.0`, elle prend `1.0`, mais ni `1` ni `latest`.

**Il n'y a pas de branche de maintenance.** Une release part toujours de `main` : un correctif s'obtient en prenant la version
suivante, pas en corrigeant une ancienne.

**Le tag git est la seule source de la version.** Aucun `package.json` ne la répète.

## Alternatives écartées

**Construire sur le serveur.** Il n'y aurait ni registre ni publication. Mais il faudrait y garder un clone, la mémoire d'un
build de Nuxt, et l'image lancée ne serait pas celle qui a été essayée.

**Poser les tags dès le push, puis essayer.** Un seul passage. Mais une image cassée serait déjà `latest`.

**Donner `latest` à chaque push sur `main`.** L'installation marcherait avant la première release. Mais une mise à jour
prendrait un travail en cours, et ses migrations.

**Une version par image.** Chacune ne changerait que quand son code change. Mais il faudrait dire quelles versions
s'accordent, pour deux images qu'un même fichier déploie.

## Conséquences

- Tant qu'aucune release n'existe, `latest` n'existe pas : il faut déployer `main`.
- Une release n'est disponible qu'après la CI et deux essais, sur un commit que `main` a déjà vérifié. C'est le prix d'un tag qui
  ne désigne que ce qui a été essayé.
- Les images passées par un essai raté restent sur GHCR, sans tag.
- Le jour où le firmware est publié à son propre rythme, ses tags git porteront un préfixe
  ([ADR-0025](0025-un-seul-depot.md)).
