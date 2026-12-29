---
name: review-changes
description: Relecture dans matrixled-ssr par des sous-agents, avec retours contestés et corrections. À utiliser pour relire une spec, une branche, une PR ou un correctif, et quand l'utilisateur demande de lancer une review ou des agents de review.
---

# Relire des changements

Les critères sont dans [CRITERIA.md](CRITERIA.md). Cette skill décrit la procédure : qui relit quoi, comment trier, quand s'arrêter.

## 1. Cadrer

- **Checkout** : il doit être sur la branche relue, car les tests, l'essai et les corrections s'y font. Si l'utilisateur désigne une autre branche ou une autre PR, s'y placer quand le checkout n'a aucun changement non commité ; sinon, ou si un autre worktree occupe déjà cette branche, lui demander où relire.
- **Diff** : celui que l'utilisateur désigne, sinon la branche depuis sa base (`git diff <base>...HEAD`). S'il y a des changements non commités, en faire partie : `git diff $(git merge-base <base> HEAD)`, plus les fichiers non suivis de `git status`. Noter dès maintenant s'il y en avait : l'étape 4 en dépend. Un diff vide arrête la relecture.
- **Base d'une PR empilée** : la branche de la PR du dessous. Si celle-ci a été fusionnée en squash et que la branche n'a pas été rebasée, prendre pour base le dernier commit de la PR du dessous.
- **Références** : l'issue et ses critères, les specs et les ADR qu'elle cite, et l'intention de l'utilisateur quand il n'y a pas d'issue.
- **Angles** : un seul relecteur généraliste pour un petit correctif (un seul sujet, ni spec ni migration) et pour un diff hors du tableau (CI, Docker, scripts, instructions des agents). Sinon un relecteur par angle qui a un objet dans ce diff.

| Diff | Angle | Ce que le relecteur cherche |
|---|---|---|
| Spec | Logique | Règles contradictoires, cas courants non décrits, calculs faux, critères non testables |
| Spec | Cohérence | Écarts avec les autres specs, les ADR, le glossaire et les issues |
| Spec | Faisabilité | Affirmations sur le code, les bibliothèques ou le matériel, vérifiées à la source |
| Code | Spec et tests | Chaque critère, un par un : implémenté, et testé par un test qui échouerait sans le code |
| Code | Backend | Droits, guards, validation, transactions et concurrence, canal de contrôle, migrations |
| Code | Protocole | Offsets, tailles, signes et ordre des octets face à la spec, entrées malformées, vecteurs de test |
| Code | Renderer | Goroutines et sockets qui fuient, courses, arrêt propre, allocations dans la boucle de rendu |
| Code | Firmware | Mémoire, partage entre cœurs, reconnexion, brochage face à `HARDWARE.md` |
| Code | Interface | Rendu mobile et bureau, états vides et d'erreur, textes fr et en, rafraîchissement par SSE |

## 2. Lancer les relecteurs

En parallèle, en un seul passage. Sans outil de sous-agent, relire soi-même angle par angle et le dire dans le compte rendu. Si les instructions personnelles de l'utilisateur donnent un modèle ou un outil pour la relecture, les employer. Chaque brief contient :

- le dépôt, la commande du diff, les références à lire, en commençant par `.claude/skills/review-changes/CRITERIA.md` ;
- l'angle du relecteur, avec les points précis de ce diff à vérifier ;
- **lecture seule** : le checkout reste tel quel, les fichiers d'essai vont hors du dépôt ;
- **qui lance les tests** : le relecteur « Spec et tests » (ou le généraliste) est le seul, car tous partagent la base `matrixled_test`. Inutile si seul du Markdown a changé ;
- **le rendu** : 10 retours au plus, seulement ceux qui changent un comportement, une garantie ou une règle du projet. Pour chacun : gravité, `fichier:ligne`, scénario concret qui échoue, règle concernée. « Rien d'important » est une réponse valable.

**Essai dans un navigateur**, quand le diff change une page : **avant de lancer les relecteurs**, appliquer les migrations à la base de dev puis reformater `database/schema.ts`, que la commande réécrit (`pnpm exec prettier --write database/schema.ts`), pour laisser le checkout tel qu'il était ; démarrer `pnpm dev` s'il ne tourne pas déjà, et donner l'URL au relecteur « Interface » (ou au généraliste). Il crée son propre compte, car l'utilisateur peut tester en même temps, ouvre chaque page modifiée en largeur de téléphone et de bureau, et observe le chargement, les interactions et la console. S'il n'a pas de navigateur, la session fait cet essai elle-même.

**Essai sur la dalle**, quand le diff change le firmware : c'est l'utilisateur qui le fait. Lui donner la marche à suivre dans le compte rendu.

Étape finie quand chaque relecteur a répondu ou échoué. Un relecteur en échec est relancé une fois ; s'il échoue encore, son angle va dans « non vérifié ». Jusque-là, le code relu ne bouge pas.

## 3. Réfuter

Pour chaque retour, ouvrir le code ou la doc cités et tenter de **réfuter** : le scénario se produit-il vraiment ? est-il déjà traité ailleurs ? la règle dit-elle bien cela ? quelqu'un le rencontrera-t-il ? La gravité annoncée ne compte pas, seul le scénario compte.

Classer chaque retour, sans exception :

- **À corriger** : le scénario tient et la correction est évidente (bug, écart avec la spec, critère sans test).
- **À décider** : il tient, mais la réponse change une décision, le périmètre ou l'interface.
- **Écarté** : réfuté, cas tordu, ou gain inférieur à la complexité ajoutée. Noter la raison en une ligne.

## 4. Corriger

Corriger tout ce qui est « à corriger », avec un test qui échouait avant pour un bug, et la doc en même temps que le code. Puis relancer les commandes des composants touchés, sauf si seul du Markdown a changé.

Des corrections confiées à un sous-agent partent avec un brief **ciblé** : chaque retour retenu avec son `fichier:ligne`, la correction attendue, et seulement les passages de doc qu'elle touche.

Sur une PR dont tout est commité, commiter les corrections à part et les pousser. Dès qu'il y avait des changements non commités au cadrage, PR ou non, ne rien commiter ni pousser, et noter les fichiers et les passages corrigés pour l'étape suivante.

## 5. Relire les corrections

Un second et dernier passage, s'il y a eu des corrections : **un seul relecteur**, sur les corrections seulement, qui cherche surtout les régressions. Réfuter et corriger de la même façon, puis **s'arrêter** : ce qui reste va dans le compte rendu. Un passage de plus se fait à la demande de l'utilisateur.

## 6. Rendre compte

Un résumé court :

- **corrigé** : une ligne par point ;
- **écarté** : les retours que le relecteur jugeait graves, avec la raison ;
- **non vérifié** : ce qui n'a pas pu l'être (navigateur, dalle, CI, relecteur en échec).

Puis une question par point « à décider », avec l'outil de questions interactives s'il existe. L'utilisateur n'a pas lu le code : partir de ce qu'il **voit** (une page, une dalle, un message), donner un exemple concret, les options et une recommandation. Les noms de fichiers et de fonctions restent hors de la question.
