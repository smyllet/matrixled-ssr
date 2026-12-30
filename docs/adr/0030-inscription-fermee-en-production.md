# ADR-0030 — L'inscription est fermée par défaut en production

**Statut** : Accepté — 2026-12-30

## Contexte

`POST /api/v1/auth/signup` est publique. Une fois la plateforme en ligne, quiconque connaît son adresse peut créer un
compte. La première production ne sert qu'à son propriétaire, qui doit quand même pouvoir créer le sien.

## Décision

**L'inscription est fermée quand `NODE_ENV` vaut `production`, ouverte sinon.** La variable `SIGNUP_ENABLED` l'emporte
partout sur ce défaut.

- Fermée, l'API répond `403` avec le code `E_SIGNUP_CLOSED`, avant de valider la requête : la règle d'unicité dirait
  sinon quels emails ont un compte.
- `GET /api/v1/auth/signup`, publique, dit si l'inscription est ouverte. Le dashboard s'en sert pour cacher le lien et
  le formulaire ; c'est l'API qui refuse.

**`node ace user:create` crée un compte dans tous les cas**, avec la même validation que l'inscription. Elle demande le
mot de passe et ne l'accepte ni en argument ni en option : il resterait dans l'historique du shell.

## Alternative écartée

**Laisser le premier visiteur créer l'unique compte.** Il n'y aurait ni variable ni commande. Mais quiconque trouve
l'adresse avant le propriétaire prendrait ce compte.

## Conséquences

- Créer un compte en production demande un accès au serveur.
- Changer `SIGNUP_ENABLED` demande un redémarrage.
- À revoir le jour où la plateforme s'ouvre à d'autres utilisateurs : il faudra des invitations, et limiter le débit des
  routes d'authentification.
