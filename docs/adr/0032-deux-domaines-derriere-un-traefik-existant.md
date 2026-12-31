# ADR-0032 — En production, deux domaines derrière un Traefik existant

**Statut** : Accepté — 2026-12-31

## Contexte

La production tient sur un serveur, qui peut héberger d'autres applications : les ports 80 et 443 et les certificats
appartiennent alors à un proxy commun. Le dashboard emploie un cookie de session, des notifications SSE et des chemins relatifs
à son origine. Les devices exigent un certificat reconnu ([ADR-0028](0028-verification-tls-du-firmware.md)), et la
plateforme n'a qu'une instance d'Adonis ([ADR-0024](0024-canal-de-controle-sur-le-serveur-http.md)).

## Décision

**Le fichier Compose de production ne contient pas de proxy.** Il se branche par des labels sur un Traefik existant, et ne
publie aucun port.

**La webapp et le renderer ont chacun leur nom de domaine.** Celui de la webapp sert le dashboard, l'API et le canal de
contrôle. Celui du renderer ne sert que les devices et le simulateur.

**Adonis sert le dashboard**, généré en fichiers statiques et placé dans son image.

**Le conteneur de la webapp applique les migrations à chaque démarrage**, avant de lancer le serveur. Si elles échouent, le
serveur ne démarre pas.

## Alternatives écartées

**Fournir Caddy ou Traefik dans le Compose.** L'installation serait complète sur un serveur vide. Mais deux proxys ne
peuvent pas tenir les ports 80 et 443 de la même machine.

**Un seul domaine, avec un chemin pour le renderer.** Il n'y aurait qu'une entrée DNS et une variable. Mais le navigateur
enverrait le cookie de session au renderer, qui n'en a pas l'usage, et déplacer le renderer sur une autre machine demanderait de
relayer son flux ou de changer son adresse.

**Un conteneur nginx pour le dashboard.** Adonis n'aurait pas à servir de fichiers. Mais ce serait une image et des règles
de routage de plus, et l'interface et l'API pourraient être de versions différentes.

**Un serveur Nuxt.** C'est ce que fait le développement. Mais le dashboard est une SPA : ce serveur ne ferait que rendre des
fichiers et relayer `/api`.

**Un service séparé pour les migrations.** Il ne tournerait qu'une fois par déploiement, même avec plusieurs instances.
Mais il n'y en a qu'une, et un redémarrage de la webapp seule pourrait se faire sans lui.

## Conséquences

- Un serveur sans Traefik doit en installer un d'abord, ou adapter les labels à son proxy.
- Une mise à jour coupe le dashboard le temps d'un redémarrage. Les dalles continuent
  ([ADR-0008](0008-renderer-autonome.md)), sauf pendant celui du renderer.
- Revenir à une version antérieure à une migration demande de restaurer une sauvegarde.
- À revoir avec une seconde instance d'Adonis : les migrations demanderaient alors leur propre étape.

La procédure est dans [DEPLOYMENT.md](../DEPLOYMENT.md).
