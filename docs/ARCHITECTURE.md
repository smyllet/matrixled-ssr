# Architecture

> Vocabulaire : voir le [glossaire](GLOSSARY.md). Décisions et alternatives écartées : voir les [ADR](adr/).

## Vue d'ensemble

```
   Navigateur
        │ HTTP/JSON (session)
        ▼
┌───────────────────┐
│   Nuxt (SPA)      │  Dashboard : appairage, scènes, supervision
└─────────┬─────────┘
          │ ▲  HTTP/JSON — API REST, types partagés via Tuyau
          │ │  SSE — Adonis notifie le dashboard d'un changement
          ▼ │  Enveloppe JSON versionnée {v, type, payload}
┌───────────────────┐      ┌──────────────┐
│  AdonisJS         │─────▶│  PostgreSQL  │   Adonis est le SEUL à accéder à la base
│  PLAN DE CONTRÔLE │      └──────────────┘
└─────────┬─────────┘
          ▲
          │  WSS — le renderer compose vers Adonis, jamais l'inverse
          │  Enveloppe JSON versionnée {v, type, payload}
          │
    ┌─────┴──────────────────────────┐
    │                                │
┌───┴────────────┐          ┌────────┴───────────┐
│ Renderer       │          │ Renderer           │
│ par défaut     │          │ auto-hébergé       │
│ (plateforme)   │          │ (chez l'utilisateur)│
│ multi-tenant   │          │ mono-tenant, NAT   │
│ PLAN DE DONNÉES│          │ PLAN DE DONNÉES    │
└───┬────────────┘          └────────┬───────────┘
    │                                │
    │   WebSocket binaire, ~30 FPS   │
    ▼                                ▼
┌────────────────┐          ┌────────────────────┐
│ Matrix Portal  │          │ Matrix Portal      │
│ S3 + HUB75     │          │ S3 + HUB75         │
└────────────────┘          └────────────────────┘
         ▲
         │  Le simulateur est un device du registre,
         │  même protocole, sans matériel
    ┌────┴─────────┐
    │ Simulateur   │
    │ (page Nuxt)  │
    └──────────────┘
```

## Responsabilités

| Composant | Rôle | Ne fait pas |
|-----------|------|-------------|
| **Nuxt** | Dashboard : appairage, configuration des cartes par USB, édition de scènes, supervision. Sert aussi la page du simulateur | En tant que dashboard, ne parle jamais à un renderer |
| **Simulateur** | Page du dashboard qui tient le rôle du matériel, sur un device déclaré `kind = simulator`, et parle le protocole device ([SIMULATOR.md](SIMULATOR.md)) | Ne partage aucun code avec le renderer, et n'emprunte l'identité d'aucune dalle |
| **AdonisJS** | Plan de contrôle : authentification, registre, persistance, assignation | N'est jamais dans le chemin de rendu |
| **PostgreSQL** | Source de vérité unique | N'est lu que par Adonis |
| **Renderer** | Plan de données : calcule les frames, tient les connexions device | N'accède jamais à la base |
| **Device** | Reçoit, décode, écrit sur la dalle. Une carte garde aussi ses réglages en flash | Aucune logique d'affichage |

La séparation **plan de contrôle / plan de données** est la clé de lecture de toute l'architecture. Le plan de
contrôle est peu fréquent, typé lâchement, tolérant à la latence. Le plan de données est à cadence fixe, binaire,
et sensible à la milliseconde. Ils n'ont ni le même transport, ni le même format, ni les mêmes garanties.

## Les cinq protocoles

| # | Chemin | Transport | Format | Cadence | Spécification |
|---|--------|-----------|--------|---------|---------------|
| 1 | Renderer → Device | WebSocket | **Binaire** | 1 à 60 FPS, 30 par défaut | [PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md) |
| 2 | Renderer ↔ Adonis | WSS sortant | JSON versionné | Événementiel | [PROTOCOL-CONTROL.md](PROTOCOL-CONTROL.md) |
| 3 | Device → Adonis | HTTP | JSON | Au démarrage, puis si le renderer refuse le device ou reste introuvable | [PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md#bootstrap) |
| 4 | Adonis → Navigateur | SSE | JSON versionné | Événementiel | [PROTOCOL-DASHBOARD.md](PROTOCOL-DASHBOARD.md) |
| 5 | Navigateur ↔ Carte | Série USB | JSON versionné, une ligne par message | À la configuration de la carte | [PROTOCOL-USB.md](PROTOCOL-USB.md) |

Le JSON du protocole 2 n'est pas une entorse au principe « binaire uniquement » : ce principe ne s'applique qu'au
protocole 1, où le coût de parsing est payé trente fois par seconde sur un microcontrôleur.

Le protocole 4 est le seul par lequel la plateforme **remonte** vers le navigateur. Il ne porte que des notifications de changement,
réduites à un identifiant : le dashboard relit ensuite la ressource par l'API REST
([ADR-0022](adr/0022-notifications-dashboard-par-sse.md)).

Le protocole 5 ne passe pas par le réseau : la carte est branchée à l'ordinateur qui affiche le dashboard
([ADR-0034](adr/0034-configuration-de-la-carte-par-usb.md)).

## Ports

| Service | Port | Exposé à |
|---------|------|----------|
| Nuxt | 3000 | Navigateur |
| AdonisJS | 3333 | Navigateur, renderers, devices |
| Renderer — WebSocket device | 8889 | Devices du réseau |
| PostgreSQL (développement) | 5433 | Adonis uniquement |

Ce sont les ports de développement. En production (`docker/compose.production.yml`), **aucun n'est publié** : un reverse
proxy leur donne deux noms de domaine, en HTTPS
([ADR-0032](adr/0032-deux-domaines-derriere-un-traefik-existant.md)). [DEPLOYMENT.md](DEPLOYMENT.md) décrit l'installation.

| Adresse publique | Servie par |
|------------------|------------|
| `wss://<domaine du renderer>/` | le renderer par défaut |
| `https://<domaine de la webapp>/`, dont `/api`, `/__transmit` et le canal de contrôle | AdonisJS, port 3333 |

AdonisJS y sert aussi le dashboard, généré en fichiers statiques : il n'y a pas de serveur Nuxt en production. Un chemin
inconnu y reçoit la page du dashboard, qui affiche la route demandée, sauf sous `/api`, `/__transmit` et `/health`, où il
reste un `404` JSON.

Un renderer **n'expose aucun port à la plateforme**. Le seul port qu'il ouvre sert à ses devices.

## Démarrage d'un device

```
1. Le device s'allume. Il connaît l'adresse de la plateforme et son token (enregistrés par USB).
2. GET /api/v1/device/bootstrap        (authentifié par le token device)
       ──▶ { data: { renderer_urls, panel: { width, height, chain }, scene_version } }
3. Il met la réponse en cache local, si elle porte une adresse utilisable et sa taille de dalle.
4. Il choisit une URL selon son transport (wss d'abord) et ouvre un WebSocket.
5. Il envoie son token en premier message binaire.
6. Le renderer valide, répond CONFIG, puis pousse une FULL_FRAME et commence à streamer.
```

**Si la plateforme ne répond pas à l'étape 2**, le device repart sur sa réponse en cache. Sans ce cache, une panne
de la plateforme empêcherait tout redémarrage, ce qui contredirait l'autonomie promise par
[ADR-0008](adr/0008-renderer-autonome.md). Un token refusé par la plateforme, lui, arrête le device : chaque
cas est dans [PROTOCOL-DEVICE.md](PROTOCOL-DEVICE.md#bootstrap).

**Le device reprend à l'étape 2, sans redémarrer**, quand son renderer le refuse ou après cinq tentatives échouées
d'affilée. Il retrouve ainsi son renderer après une réassignation ou un changement d'adresse
([ADR-0029](adr/0029-un-refus-du-renderer-rappelle-le-bootstrap.md)).

## Frontière de confiance

Un renderer auto-hébergé est opéré par l'utilisateur, sur son réseau. Il n'est pas un composant interne, et
l'architecture doit le traiter comme tel.

### Sens de connexion

Le renderer **compose toujours vers** Adonis. Aucune connexion entrante vers un renderer depuis la plateforme,
jamais — c'est l'hypothèse NAT, et elle doit tenir de bout en bout dans toute la documentation.

### Un renderer est une entrée non fiable

- Il ne peut pas revendiquer un device qui ne lui est pas assigné : Adonis vérifie l'assignation, il ne fait pas
  confiance à ce que le renderer déclare.
- Tout état qu'il remonte est validé et borné avant d'être persisté.
- Il ne reçoit que les objets de ses propres devices assignés — jamais le registre global.

### Isolation multi-tenant du renderer par défaut

Le renderer de la plateforme sert plusieurs utilisateurs. L'isolation est une **obligation spécifiée**, pas une
propriété espérée : chaque objet poussé porte son propriétaire, et le renderer cloisonne par connexion device.

### Négociation de capacités

Un renderer auto-hébergé sera toujours en retard d'une version sur la plateforme. À la connexion, il annonce sa
version et ses capacités ; Adonis **refuse d'assigner une scène** utilisant des primitives qu'il ne sait pas
rendre, plutôt que de le laisser afficher un résultat faux.

Le vocabulaire de capacités se remplit au fil des primitives ajoutées : aujourd'hui, `text` seulement. Voir [SELF-HOSTING.md](SELF-HOSTING.md).

### Révocation

Le renderer met en cache les empreintes de tokens device pour rester autonome
([ADR-0008](adr/0008-renderer-autonome.md)). Une révocation n'est donc **pas instantanée**. Trois mécanismes la
bornent : une révocation poussée aussitôt sur le canal de contrôle, un **bail de session** par device qui
expire faute de contact avec la plateforme ([ADR-0015](adr/0015-bail-de-session-device.md)), et un comportement
défini quand le renderer est hors ligne. La fenêtre d'exposition est donc finie, et sa durée se règle par dalle.
Voir [PROTOCOL-CONTROL.md](PROTOCOL-CONTROL.md).

### Création de comptes

L'inscription est publique : quiconque connaît l'adresse de la plateforme pourrait créer un compte. Elle est donc
**fermée par défaut en production**, et `SIGNUP_ENABLED` la rouvre. Fermée, l'API refuse avec `E_SIGNUP_CLOSED`, et les
comptes se créent sur le serveur avec la commande `user:create` ([DEPLOYMENT.md](DEPLOYMENT.md#premier-affichage)). Voir
[ADR-0030](adr/0030-inscription-fermee-en-production.md).

## Resynchronisation

Quand un renderer redémarre ou que sa connexion de contrôle est rompue, son état peut avoir divergé.

À la reconnexion, Adonis lui envoie son **registre complet**, comme il le fait après chaque changement
([ADR-0026](adr/0026-registre-complet-a-chaque-changement.md)). Le renderer le compare au sien et applique la différence.
L'opération est idempotente : la rejouer ne produit aucun effet de bord.

C'est le pendant de ce qu'une architecture à état partagé aurait fourni gratuitement. C'est le coût assumé de
[ADR-0007](adr/0007-plan-de-controle-wss.md).
