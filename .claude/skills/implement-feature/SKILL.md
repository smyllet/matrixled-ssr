---
name: implement-feature
description: Implémentation dans matrixled-ssr, de l'issue à la PR en brouillon relue. À utiliser pour implémenter une issue, une évolution de spec ou un correctif, et quand l'utilisateur demande de lancer l'implémentation, dans un sous-agent ou non.
---

# Implémenter

Se termine par une PR en brouillon, relue et corrigée, que l'utilisateur relit et essaie. **Le merge attend sa demande**, de même que la création ou la fermeture d'une issue.

## 1. Partir de l'issue et de la spec

Lire l'issue, les specs et les ADR qu'elle cite, et ses dépendances (`Depends on #N`). Lister ses critères d'acceptation et les numéroter dans l'ordre : `33-2` est le deuxième critère de l'issue #33. Une spec qui laisse une question ouverte, ou une issue sans critère, se règle d'abord avec l'utilisateur. Un correctif part du comportement attendu par la spec existante.

Un travail plus large que l'issue donne une nouvelle issue à proposer, pas un périmètre élargi.

## 2. Choisir la branche

- **Cas courant** : la spec existe déjà. Une branche depuis `main`, doc et code ensemble.
- **Nouvelle spec, ou ADR qui se discute** : deux PR, `docs:` puis le code. Tant que la première est ouverte, la branche du code part d'elle et la prend pour base ; une fois fusionnée, partir de `main`.

## 3. Écrire le code

Une **feature** part dans un sous-agent, pour que la session garde son contexte pour la relecture. Un **correctif** s'écrit dans la session, de même qu'une feature quand il n'y a pas d'outil de sous-agent. Si les instructions personnelles de l'utilisateur donnent un modèle ou un outil pour l'implémentation, les employer.

Chaque tour d'un sous-agent relit tout son contexte : le brief le garde **léger**. Il contient :

- le checkout et la branche ;
- l'issue avec ses critères numérotés, et seulement les sections de specs et d'ADR qui la concernent ;
- les décisions prises avec l'utilisateur qui n'y figurent pas ;
- les fichiers proches à prendre pour modèle, nommés un par un ;
- la manière de travailler : grouper en un seul tour les lectures et les commandes indépendantes, lire chaque fichier une fois ; ne lancer que les tests touchés pendant le travail, la suite complète à la fin, en ne lisant que le résumé et les échecs ;
- la vérification par les commandes du composant : l'essai dans un navigateur ou sur la dalle vient à la relecture ;
- **s'arrêter à des commits locaux**, sans pousser.

Une feature qui touche plusieurs composants part en **lots**, chacun dans un sous-agent neuf, dans l'ordre des dépendances : le backend avant le dashboard, le codec et ses vecteurs avant ce qui les emploie. Le brief d'un lot nomme ce que le précédent a livré.

Un changement du protocole device modifie ensemble `docs/PROTOCOL-DEVICE.md`, `protocol/vectors/` et chaque implémentation qui existe ([ADR-0025](../../../docs/adr/0025-un-seul-depot.md)).

Le sous-agent rend : les critères couverts et leur test, les écarts avec la spec et la doc modifiée en conséquence, ce qu'il n'a pas pu vérifier.

## 4. Vérifier

Contrôler soi-même la « Definition of done » de `CLAUDE.md` ; le compte rendu du sous-agent ne suffit pas. Lancer les commandes de chaque composant touché :

| Composant | Commandes |
|---|---|
| `webapp/` | `pnpm lint`, `pnpm format:check`, `pnpm typecheck`, `pnpm test`, avec PostgreSQL démarré par `docker compose up -d` à la racine |
| Autre | celles de son job dans `.github/workflows/ci.yml` |

Après un changement de route, de contrôleur ou de migration, régénérer aussi les fichiers commités, comme le font les étapes « up to date » de `.github/workflows/ci.yml` : `node ace codegen` pour `.adonisjs/`, `node ace migration:run` puis `pnpm exec prettier --write database/schema.ts` pour le schéma. La CI échoue s'ils ne sont pas à jour.

Étape finie quand chaque critère de l'étape 1 a un test, ou une raison écrite de ne pas en avoir (critère à vérifier à la main).

## 5. Ouvrir la PR et la relire

Pousser et ouvrir la PR **en brouillon**, en anglais, avec le modèle `.github/pull_request_template.md`. Lancer ensuite la skill `review-changes` sur la branche, pousser ses corrections et mettre à jour la description de la PR.

Rendre compte : le lien de la PR, le résultat de la relecture, et ce que l'utilisateur doit essayer à la main et comment.

Le modèle de PR emploie `Closes #N` seulement si tous les critères sont couverts : le merge ferme alors l'issue. Une fois la PR fusionnée, proposer de cocher la case de l'épopée.
