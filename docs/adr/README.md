# Architecture Decision Records

Chaque fichier consigne **une** décision : son contexte, le choix retenu, les alternatives écartées et les
conséquences qui en découlent.

Le but de ce dossier est de rendre les décisions **rediscutables à moindre coût**. Une décision dont on a gardé
la trace des alternatives se rouvre en lisant un fichier ; une décision dont on a perdu le raisonnement se
rouvre en refaisant toute l'analyse.

## Statuts

| Statut | Signification |
|--------|---------------|
| `Accepté` | En vigueur, le reste de la documentation s'y conforme |
| `Remplacé par ADR-XXXX` | Ne plus appliquer, voir l'ADR indiquée |
| `Proposé` | En discussion, non appliqué |

## Index

| # | Décision | Statut |
|---|----------|--------|
| [0001](0001-streaming-de-frames.md) | Streaming de frames plutôt que clip pré-rendu | Accepté |
| [0002](0002-renderer-en-go.md) | Renderer en Go, process séparé | Accepté |
| [0003](0003-websocket-binaire-tcp.md) | WebSocket binaire sur TCP pour le chemin device | Accepté |
| [0004](0004-device-vers-renderer.md) | Le device se connecte au renderer ; Adonis seul propriétaire de la base | Accepté |
| [0005](0005-hub75-dabord.md) | HUB75 d'abord, `panelType` comme point d'extension | Accepté |
| [0006](0006-modele-renderer-device-scene.md) | Modèle Renderer / Device / Scene séparé | Accepté |
| [0007](0007-plan-de-controle-wss.md) | Plan de contrôle en WSS sortant, JSON versionné | Accepté |
| [0008](0008-renderer-autonome.md) | Renderer auto-hébergé autonome sur dernier état connu | Accepté |
| [0009](0009-bootstrap-par-redirection.md) | Bootstrap device par redirection depuis la plateforme | Accepté |
| [0010](0010-postgresql-partout.md) | PostgreSQL partout, dev et test compris | Accepté |
| [0011](0011-auth-premier-message.md) | Authentification device par premier message binaire | Accepté |
| [0012](0012-format-des-tokens.md) | Token à préfixe public et secret haché | Accepté |
| [0013](0013-provisionnement-du-renderer-plateforme.md) | Credential du renderer plateforme provisionné par l'environnement | Accepté |
| [0014](0014-sources-de-donnees-cote-adonis.md) | Les sources de données appartiennent à Adonis | Proposé |
| [0015](0015-bail-de-session-device.md) | Bail de session device, borné par l'absence de contact | Accepté |
| [0016](0016-transports-declares-par-le-renderer.md) | Le renderer déclare ses transports | Accepté |
| [0017](0017-rendu-mutualise.md) | Rendu mutualisé par groupe de devices équivalents | Accepté |
| [0018](0018-geometrie-native-de-la-scene.md) | La scène porte sa géométrie native, agrandissement entier | Accepté |
| [0019](0019-cadence-portee-par-la-scene.md) | La cadence appartient à la scène, le device en pose le plafond | Accepté |
| [0020](0020-simulateur-device-declare.md) | Le simulateur est un device déclaré, pas un device emprunté | Accepté |
| [0021](0021-credential-du-simulateur-par-rotation.md) | Le simulateur obtient son credential par rotation à l'ouverture | Accepté |
| [0022](0022-notifications-dashboard-par-sse.md) | Notifications du dashboard en SSE, émises par un bus d'événements de domaine | Accepté |
| [0023](0023-typecheck-du-frontend-par-vue-tsc.md) | Type-vérification du frontend par `vue-tsc`, sur le même programme que les sources du backend | Accepté |
| [0024](0024-canal-de-controle-sur-le-serveur-http.md) | Canal de contrôle : `ws` sur le serveur HTTP d'Adonis, une connexion par renderer | Accepté |
| [0025](0025-un-seul-depot.md) | Un seul dépôt pour la plateforme, le renderer et le firmware, vecteurs de test du protocole partagés | Accepté |
| [0026](0026-registre-complet-a-chaque-changement.md) | Le registre complet envoyé au renderer à chaque changement, sans version ni différentiel | Accepté |
| [0027](0027-contact-et-etat-local-du-renderer.md) | Ce qui compte comme un contact, et où le renderer garde son état | Accepté |
| [0028](0028-verification-tls-du-firmware.md) | Le firmware vérifie TLS avec les autorités de Mozilla, sans repli sur `ws://` | Accepté |
| [0029](0029-un-refus-du-renderer-rappelle-le-bootstrap.md) | Un refus du renderer rappelle le bootstrap au lieu d'arrêter le device | Accepté |
| [0030](0030-inscription-fermee-en-production.md) | L'inscription fermée par défaut en production, les comptes créés en ligne de commande | Accepté |
| [0031](0031-polices-bitmap-embarquees.md) | Polices bitmap embarquées dans le renderer, « � » pour un caractère absent | Accepté |
| [0032](0032-deux-domaines-derriere-un-traefik-existant.md) | En production, deux domaines derrière un Traefik existant | Accepté |
| [0033](0033-images-publiees-par-la-ci.md) | Images de production construites et essayées par la CI, puis publiées sur GHCR | Accepté |
| [0034](0034-une-version-par-composant.md) | Une version par composant, la dernière webapp essayée avec le dernier renderer | Accepté |
| [0035](0035-dalle-noire-sur-un-ordinateur.md) | La dalle reste noire quand la carte est branchée à un ordinateur | Accepté |
| [0036](0036-erreurs-en-pixels.md) | La carte affiche elle-même ses erreurs, en pixels de couleur | Accepté |
| [0037](0037-configuration-declaree-au-dashboard.md) | Le matériel se déclare dans le dashboard, la carte en garde une copie | Accepté |
| [0038](0038-commandes-physiques-interpretees-par-le-serveur.md) | Le device envoie les commandes brutes, le serveur décide de leur effet | Accepté |
