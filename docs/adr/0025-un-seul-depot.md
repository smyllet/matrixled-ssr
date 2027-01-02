# ADR-0025 — Un seul dépôt pour la plateforme, le renderer et le firmware

**Statut** : Accepté — 2026-12-29

## Contexte

[ADR-0002](0002-renderer-en-go.md) a fait du renderer un programme Go déployé séparément, et le firmware sera en
C++. Ni l'un ni l'autre n'existe encore, et rien ne dit où leur code doit vivre : le dépôt ne contient que
`webapp/`, seul dossier que la CI connaisse.

Le protocole device ([PROTOCOL-DEVICE.md](../PROTOCOL-DEVICE.md)) aura **trois implémentations** dans trois
langages : Go pour le renderer, C++ pour le firmware, TypeScript pour le simulateur. Aucun compilateur ne vérifie
qu'elles s'accordent, et un désaccord sur un offset ou un signe ne se voit qu'à l'écran.

## Décision

**Tout le code vit dans ce dépôt**, un dossier par composant à la racine :

| Dossier | Contenu |
|---------|---------|
| `webapp/` | API, dashboard et simulateur, en TypeScript |
| `renderer/` | Renderer, en Go |
| `firmware/` | Firmware, projet PlatformIO |
| `hardware/` | Boîtier à imprimer, scripts CadQuery |
| `protocol/vectors/` | Vecteurs de test du protocole device, communs aux trois implémentations |

**Chaque composant garde son outillage natif** — pnpm, `go`, PlatformIO — et a son propre job de CI. Il n'y a pas
d'outil de build commun : Turbo reste interne à `webapp/`.

**Les vecteurs de test font le lien entre les trois langages.** Un vecteur est un fichier JSON : les octets d'un
message en hexadécimal, et soit les champs attendus après décodage, soit le motif de rejet. Chaque implémentation
les lit dans ses tests, dans le sens qui la concerne : encoder, décoder ou les deux. La spec reste la référence :
un vecteur qui la contredit est faux.

Un changement de protocole modifie donc la spec, les vecteurs et les implémentations existantes **dans la même
PR**.

## Alternatives écartées

**Un dépôt par composant.** Des versions et une CI indépendantes, et un auto-hébergeur ne clonerait que le
renderer. Mais un changement de protocole demanderait trois PR coordonnées, et les vecteurs un quatrième dépôt ou
des copies. L'auto-hébergement n'y gagne rien : il consomme un binaire, pas un clone.

**Le renderer ici, le firmware à part.** Le firmware a son propre cycle, puisqu'il se flashe. Mais c'est
l'implémentation la plus pénible à déboguer, donc celle qui a le plus besoin des vecteurs communs.

**Générer les trois codecs depuis un schéma.** Le désaccord deviendrait impossible par construction. Écarté pour
six types de messages à disposition fixe : le générateur coûterait plus que les codecs.

## Conséquences

- L'artefact déployable reste indépendant, comme l'exige [ADR-0002](0002-renderer-en-go.md) : partager un dépôt
  n'est pas partager un déploiement.
- `renderer/`, `firmware/` et `protocol/` sont créés avec leur premier code, et leur job de CI avec eux.
- Les vecteurs prouvent que les codecs s'accordent, pas que les échanges sont corrects : délais, reconnexion et
  backpressure restent à tester dans chaque composant.
- Si les composants sont un jour publiés à des rythmes différents, leurs tags devront porter un préfixe.
