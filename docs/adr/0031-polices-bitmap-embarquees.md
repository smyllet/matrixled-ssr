# ADR-0031 — Le renderer embarque ses polices bitmap et remplace les caractères absents

**Statut** : Accepté — 2026-12-30

## Contexte

Le nœud `text` est la première primitive de scène. Une dalle de 64×32 laisse peu de place : à cette taille, une police
vectorielle devient floue, et chaque pixel d'une lettre doit être dessiné à la main. Il faut les accents français, « œ » et
« € », sous une licence qui permet de redistribuer les fichiers.

## Décision

**Le renderer embarque trois polices « misc-fixed » de X.Org**, dans le domaine public : 5×8, 6×13 et 10×20. Une scène les
désigne par `small`, `medium` et `large`, jamais par leur nom.

**Un caractère absent de la police s'affiche « � »**, avec le glyphe que chacune contient.

## Alternatives écartées

**Spleen.** Licence BSD, dessin plus large. Mais les accents de son 5×8 sont vides, et son 6×12 n'a ni « œ » ni « € » :
il ne resterait que 8×16 et plus, soit deux lignes de 8 caractères sur une dalle de 64×32.

**Une seule taille, agrandie par un facteur entier.** Un seul fichier, mais un 5×8 doublé est grossier à côté d'un dessin
fait pour 10×20.

**Le 6×13 gras pour `medium`.** Plus lumineux de loin, mais « m », « œ » et « N » se bouchent.

**Refuser à l'enregistrement un texte contenant un caractère absent.** Adonis devrait connaître la police d'un renderer qui
peut être auto-hébergé, et d'une autre version.

**Afficher « ? », ou rien.** Un « ? » se confond avec le texte voulu, et un caractère ignoré passe inaperçu.

## Conséquences

- Changer le dessin d'une taille change l'image des scènes existantes : ses dimensions sont dans
  [DATA-MODEL.md](../DATA-MODEL.md#le-nœud-text).
- Un emoji fait de plusieurs points de code affiche plusieurs « � ».
- Les polices sont à chasse fixe et s'écrivent de gauche à droite : ni ligatures, ni arabe, ni hébreu.
