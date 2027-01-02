# MatrixLED SSR

**Rendu déporté pour matrices LED physiques.** Le serveur calcule les images, le microcontrôleur se contente de
les afficher.

> Le « SSR » du nom désigne le **rendu des frames côté serveur**, pas du rendu HTML côté serveur. Le frontend
> est une SPA.

## Le problème

Un ESP32 n'a ni la mémoire, ni la puissance, ni la connectivité pour faire tourner de la logique d'affichage
riche : animations, données externes, configuration utilisateur. Chaque nouvelle fonctionnalité impose de
reflasher chaque appareil.

## L'approche

Déporter le rendu sur le serveur et ne transmettre que des pixels.

```
Nuxt (SPA) ──▶ AdonisJS ──▶ PostgreSQL        Plan de contrôle
                   ▲
                   │ WSS sortant, JSON versionné
                   │
              Renderer (Go)                    Plan de données
                   │
                   │ WebSocket binaire, ~30 FPS
                   ▼
          Matrix Portal S3 + dalle HUB75
```

Le serveur porte la configuration, le rendu, la logique et l'interface. Le firmware reçoit, décode, écrit sur la
dalle — rien d'autre.

La plateforme fournit un **renderer par défaut** mutualisé, et prévoit que les utilisateurs puissent héberger
**leur propre renderer** sur leur réseau. C'est cette perspective qui structure une bonne part de l'architecture.

## État du projet

| Composant | État |
|-----------|------|
| API AdonisJS — authentification, CRUD devices / scènes / renderers, bootstrap device | En place |
| Canal de contrôle renderer ↔ Adonis | Partiel : connexion, présence, `renderer.hello` et `sync.full`. Ni `device.status`, ni `renderer.metrics`, ni négociation de capacités |
| Dashboard Nuxt — listes, création, édition, notifications temps réel | Partiel |
| Spécifications | À jour |
| Renderer Go | Partiel : sert les devices que la plateforme lui assigne, et affiche le texte de leurs scènes, fixe ou défilant. Il garde son registre sur disque et applique le bail de chaque device. Pas de remontée d'état |
| Firmware | Partiel : demande l'adresse de son renderer à la plateforme, la garde en cache et affiche les frames sur la dalle. WiFi, adresse de la plateforme et token viennent de la configuration locale. Pas de `STATUS_UPDATE` |
| Simulateur | Partiel : une page qui ouvre un device simulateur, par rotation du credential et bootstrap, et affiche les frames. Ni `STATUS_UPDATE`, ni reconnexion automatique |

Le code est en retard sur les specs : celles-ci décrivent la cible. L'écart se lit dans les
[issues](https://github.com/smyllet/matrixled-ssr/issues), et dans les notes « État actuel » des specs concernées.

## Documentation

Commencer par le [glossaire](docs/GLOSSARY.md) puis l'[architecture](docs/ARCHITECTURE.md).

| Document | Contenu |
|----------|---------|
| [GLOSSARY.md](docs/GLOSSARY.md) | Vocabulaire — un terme, un sens |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | Topologie, responsabilités, frontière de confiance |
| [adr/](docs/adr/) | Les décisions, avec les alternatives écartées |
| [DATA-MODEL.md](docs/DATA-MODEL.md) | Renderer / Device / Scene, credentials |
| [PROTOCOL-DEVICE.md](docs/PROTOCOL-DEVICE.md) | Protocole binaire renderer ↔ device |
| [PROTOCOL-CONTROL.md](docs/PROTOCOL-CONTROL.md) | Protocole de contrôle renderer ↔ Adonis |
| [SELF-HOSTING.md](docs/SELF-HOSTING.md) | Contrat d'un renderer tiers |
| [SIMULATOR.md](docs/SIMULATOR.md) | Simulateur, implémentation de référence |
| [DEPLOYMENT.md](docs/DEPLOYMENT.md) | Installer la plateforme sur un serveur, la mettre à jour, la sauvegarder |
| [HARDWARE.md](docs/HARDWARE.md) | Matériel, brochage, alimentation |
| [hardware/](hardware/README.md) | Boîtier à imprimer : échantillons de façade et façade complète |
| [PERFORMANCE.md](docs/PERFORMANCE.md) | Bande passante, budgets, méthode de mesure |

**Les décisions sont rediscutables.** Chaque ADR nomme l'alternative écartée et pourquoi, précisément pour
qu'on puisse rouvrir un choix en lisant un fichier plutôt qu'en refaisant l'analyse.

## Stack

| Couche | Technologie |
|--------|-------------|
| Frontend | Nuxt 4, Vue 3, Tailwind 4, shadcn-nuxt |
| API | AdonisJS 7, Lucid, VineJS, Bouncer |
| Types partagés | Tuyau |
| Base | PostgreSQL |
| Renderer | Go |
| Firmware | ESP32-S3, Arduino, Adafruit Protomatter |

## Démarrage

Prérequis : Node 24+, pnpm 10+, Docker.

```bash
docker compose up -d          # PostgreSQL, sur 127.0.0.1:5433

cd webapp
pnpm install

cp apps/backend/.env.example apps/backend/.env
cd apps/backend && node ace generate:key && node ace migration:run && cd ../..

pnpm dev
```

- API : http://localhost:3333
- Dashboard : http://localhost:3000

L'inscription est ouverte en développement et fermée en production, sauf si `SIGNUP_ENABLED` dit le contraire. Dans tous
les cas, une commande crée un compte, en demandant le mot de passe :

```bash
cd webapp/apps/backend && node ace user:create   # depuis le build de production : node ace.js user:create
```

Pour ouvrir le dashboard au réseau local, `pnpm dev:lan` : Nuxt affiche l'adresse à utiliser. L'API reste sur `localhost`,
le dashboard la relaie.

La suite de tests vise une base dédiée, `matrixled_test`, créée par `compose.yml` au premier démarrage. Si elle
manque — volume créé avant l'ajout du script d'initialisation — la recréer avec `docker compose down -v && docker compose up -d`.

Le renderer se lance à part, une fois la plateforme démarrée : voir [renderer/README.md](renderer/README.md).
Pour voir son image dans le dashboard, voir le [simulateur](docs/SIMULATOR.md#lancer-le-renderer-et-le-simulateur) ;
sur une vraie dalle, voir [firmware/README.md](firmware/README.md).

Pour l'installer sur un serveur, voir [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

## Licence

MIT.
