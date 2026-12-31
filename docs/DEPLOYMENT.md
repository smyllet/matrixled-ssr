# Déployer la plateforme

> Décisions : [ADR-0032](adr/0032-deux-domaines-derriere-un-traefik-existant.md) (topologie),
> [ADR-0033](adr/0033-images-publiees-par-la-ci.md) (images), [ADR-0034](adr/0034-une-version-par-composant.md) (versions).
> Adresses et ports : [ARCHITECTURE.md](ARCHITECTURE.md#ports).

Installe le dashboard, l'API, le renderer par défaut et PostgreSQL sur un serveur, derrière un Traefik.

## Prérequis

- **Docker 25** ou plus récent, avec Compose 2, en amd64 ou arm64.
- **Deux noms de domaine** qui pointent vers le serveur, par exemple `matrixled.example.com` pour la webapp et
  `matrixled-renderer.example.com` pour le renderer.
- **Un Traefik en service**, avec son fournisseur Docker. Trois de ses noms sont à relever :

| À trouver | Valeur par défaut | Variable |
|-----------|-------------------|----------|
| Le réseau Docker qu'il partage avec les applications | `traefik` | `TRAEFIK_NETWORK` |
| Son point d'entrée HTTPS, sur le port 443 | `websecure` | `TRAEFIK_ENTRYPOINT` |
| Son résolveur de certificats | `letsencrypt` | `TRAEFIK_CERT_RESOLVER` |

Le plus sûr est de regarder une application qu'il sert déjà, en remplaçant `<application>` par le nom de son conteneur :

```bash
docker inspect <application> --format '{{json .Config.Labels}}' | tr ',' '\n' | grep traefik
docker inspect <application> --format '{{range $nom, $_ := .NetworkSettings.Networks}}{{println $nom}}{{end}}'
```

Le point d'entrée suit `entrypoints`, le résolveur suit `certresolver`. S'ils n'y sont pas, ils sont dans la configuration de
Traefik : son `traefik.yml`, ou `docker inspect <traefik> --format '{{json .Args}}'`.

Le certificat doit venir d'une autorité publique, comme Let's Encrypt : le firmware refuse tout autre certificat
([ADR-0028](adr/0028-verification-tls-du-firmware.md)).

## Choisir la version

La webapp et le renderer ont chacun leur version : `WEBAPP_VERSION` et `RENDERER_VERSION`. **Seule la dernière webapp avec le
dernier renderer est garantie**, donc les mettre à jour ensemble.

| Valeur | Contenu |
|--------|---------|
| `latest` (défaut) | La plus haute version publiée de ce composant |
| `1.2.3` | Cette version, qui ne change jamais. Conseillé : chaque mise à jour est alors un choix |
| `1.2`, `1` | La plus haute version de cette ligne. Pas de `0` |
| `main` | Le dernier commit de `main`. Ses migrations peuvent interdire de revenir à une version publiée |
| `sha-<7 caractères>` | Ce commit de `main` |

**Tant qu'un composant n'a pas de [release](https://github.com/smyllet/matrixled-ssr/releases), son `latest` n'existe pas :
mettre sa variable à `main`.**

Une erreur `denied` ou `unauthorized` au téléchargement signifie que les images sont encore privées, comme tout paquet GHCR à
sa première publication. Au choix :

- les rendre publiques, une fois pour toutes, dans *Package settings* → *Change visibility* de
  [`webapp`](https://github.com/users/smyllet/packages/container/package/matrixled-ssr%2Fwebapp) et de
  [`renderer`](https://github.com/users/smyllet/packages/container/package/matrixled-ssr%2Frenderer) ;
- ou connecter Docker à GHCR avec un token GitHub limité à `read:packages` : `docker login ghcr.io`.

## Variables

| Variable | Obligatoire | Contenu |
|----------|-------------|---------|
| `MATRIXLED_DOMAIN` | oui | Le nom de domaine de la webapp seul, sans `https://` |
| `RENDERER_DOMAIN` | oui | Celui du renderer, où se connectent les devices |
| `APP_KEY` | oui | Clé qui chiffre les cookies |
| `DB_PASSWORD` | oui | Mot de passe de PostgreSQL |
| `PLATFORM_RENDERER_TOKEN` | oui | Token du renderer par défaut ([ADR-0013](adr/0013-provisionnement-du-renderer-plateforme.md)) |
| `WEBAPP_VERSION`, `RENDERER_VERSION` | tant que le composant n'a pas de release | [Version](#choisir-la-version) de chaque image |
| `TRAEFIK_NETWORK`, `TRAEFIK_ENTRYPOINT`, `TRAEFIK_CERT_RESOLVER` | si le défaut ne convient pas | [Noms de Traefik](#prérequis) |
| `SIGNUP_ENABLED` | non | `true` ouvre l'inscription à tous, fermée par défaut ([ADR-0030](adr/0030-inscription-fermee-en-production.md)) |
| `LOG_LEVEL` | non | Détail du journal de la webapp, `info` par défaut |

Générer les trois secrets, et les garder dans un gestionnaire de mots de passe :

```bash
echo "APP_KEY=$(openssl rand -hex 32)"
echo "DB_PASSWORD=$(openssl rand -hex 32)"
echo "PLATFORM_RENDERER_TOKEN=mxr_$(openssl rand -hex 6)_$(openssl rand -hex 32)"
```

Les changer ensuite, puis redéployer :

- **`APP_KEY`** déconnecte tout le monde, sans autre perte. Les mots de passe et les tokens n'en dépendent pas.
- **`PLATFORM_RENDERER_TOKEN`** remplace le token des deux côtés. Les devices n'ont rien à changer.
- **`DB_PASSWORD`** n'est lu par PostgreSQL qu'à la création de la base. Le changer d'abord dans la base, avec la
  [commande ci-dessous](#changer-le-mot-de-passe-de-la-base), sinon la webapp ne peut plus s'y connecter.

## Installer

Dans un dossier réservé à la plateforme :

```bash
curl -fLo compose.yml https://raw.githubusercontent.com/smyllet/matrixled-ssr/main/docker/compose.production.yml
(umask 077 && touch .env)   # y écrire les variables, une par ligne : NOM=valeur
docker compose up -d --wait
```

[`compose.production.yml`](../docker/compose.production.yml) se suffit à lui-même : une interface qui gère des stacks Compose peut
aussi le déployer tel quel, avec les mêmes variables.

Pour des versions publiées, prendre le fichier au tag de la release la plus récente, webapp ou renderer : celle que GitHub
marque [« Latest »](https://github.com/smyllet/matrixled-ssr/releases/latest). Ses notes en donnent l'adresse.

### Vérifier

```bash
curl https://matrixled.example.com/health/live
curl -s -o /dev/null -w '%{http_code}\n' https://matrixled-renderer.example.com/
```

La première répond `{"status":"ok"}`, la seconde `426` : le renderer est joignable et attend un WebSocket. Une erreur de
certificat ici serait aussi un refus du firmware.

## Désigner les conteneurs

Les commandes de la suite marchent quel que soit le mode d'installation. Elles emploient cette fonction, à coller une fois par
terminal, qui trouve un conteneur par le nom de son service :

```bash
matrixled() { docker ps -aq --filter "label=com.docker.compose.service=matrixled-$1"; }
```

`docker ps -a --filter label=com.docker.compose.service=matrixled-webapp` doit montrer un seul conteneur. Avec deux
installations sur le même serveur, les commandes échouent au lieu de choisir : employer alors le nom du conteneur.

## Premier affichage

1. **Créer un compte.** La commande demande le nom, l'email et le mot de passe :

   ```bash
   docker exec -it "$(matrixled webapp)" node ace.js user:create
   ```

2. **Se connecter** sur `https://matrixled.example.com`. La page *Renderers* montre celui de la plateforme, en ligne. Il n'y a
   pas de renderer à créer.
3. **Créer une scène** de 64×32, puis lui donner un texte avec « Modifier les textes » dans la liste des scènes : sans texte,
   elle est noire. Un exemple est dans [renderer/README.md](../renderer/README.md#ce-que-la-scène-doit-montrer).
4. **Créer un device** de 64×32, de type *Matériel*, avec cette scène. Copier son token, affiché une seule fois.
5. **Flasher la carte** en suivant [firmware/README.md](../firmware/README.md#configurer), sans la partie qui lance un renderer
   sur le PC. Dans `settings.h`, outre le WiFi :

   ```cpp
   #define PLATFORM_URL "https://matrixled.example.com"
   #define DEVICE_TOKEN "mxd_…"
   ```

Le journal série doit montrer `Connecting to wss://matrixled-renderer.example.com/`, puis `CONFIG received`, et la dalle
sa scène. Sans matériel, un device de type *Simulateur* s'ouvre dans la page *Simulateur*.

## Mettre à jour

1. [Sauvegarder](#sauvegarder).
2. Lire les notes des [releases](https://github.com/smyllet/matrixled-ssr/releases) des deux composants, et reprendre le
   `compose.production.yml` de [la plus récente](https://github.com/smyllet/matrixled-ssr/releases/latest) s'il a changé. Il
   fixe aussi la version de PostgreSQL.
3. Changer `WEBAPP_VERSION` et `RENDERER_VERSION`, puis redéployer : `docker compose pull && docker compose up -d --wait`.

Un tag mobile (`latest`, `main`, `1.2`) ne se met à jour que si l'image est téléchargée à nouveau. La webapp applique les
migrations avant de répondre. Si l'une échoue, elle redémarre en boucle, et la raison est dans son
[journal](#journaux-et-pannes).

**Si le `.env` contient encore `MATRIXLED_VERSION`**, la remplacer par `WEBAPP_VERSION` et `RENDERER_VERSION` avant de
redéployer avec le nouveau fichier Compose. L'ancienne variable y est ignorée sans message : les deux images passeraient à
`latest`. Les valeurs `main` et `sha-…` se reprennent telles quelles.

### Revenir en arrière

Remettre l'ancienne version et redéployer suffit **si la nouvelle n'a apporté aucune migration**. Sinon l'ancienne version
trouverait une base qu'elle ne connaît pas : restaurer la sauvegarde faite avant la mise à jour. Le journal de la webapp dit
lequel des deux s'est produit, au démarrage de la nouvelle version : `Already up to date`, ou la liste des migrations.

## Sauvegarder

Tout est dans la base : comptes, devices, scènes. Le volume du renderer se reconstruit seul.

```bash
fichier="matrixled-$(date +%F-%H%M).dump"
(umask 077 && docker exec "$(matrixled postgres)" \
  pg_dump --username=matrixled --dbname=matrixled --format=custom > "$fichier")
docker exec -i "$(matrixled postgres)" pg_restore --list < "$fichier" | grep 'TABLE DATA'
```

La dernière commande doit lister les tables. La plateforme peut rester en service. Le fichier contient les emails et les
empreintes des mots de passe : le copier hors du serveur, avec les variables de la stack, dans un endroit privé.

## Restaurer

Sur un nouveau serveur, commencer par [installer](#installer), avec la version de la sauvegarde ou une plus récente.

La sauvegarde est d'abord restaurée à côté de la base actuelle, avec le nom de son fichier :

```bash
docker exec "$(matrixled postgres)" dropdb --username=matrixled --if-exists matrixled_restored
docker exec "$(matrixled postgres)" createdb --username=matrixled matrixled_restored
docker exec -i "$(matrixled postgres)" \
  pg_restore --username=matrixled --dbname=matrixled_restored --exit-on-error < matrixled-2026-12-30-1200.dump \
  && echo 'Restauration réussie'
```

**Sans `Restauration réussie`, s'arrêter là** : la base actuelle est intacte et la plateforme est toujours en service. Sinon,
remplacer l'ancienne base, **ce qui l'efface** :

```bash
docker stop "$(matrixled renderer)" "$(matrixled webapp)"
docker exec "$(matrixled postgres)" dropdb --username=matrixled --maintenance-db=postgres --force matrixled
docker exec "$(matrixled postgres)" psql --username=matrixled --dbname=postgres \
  --command='ALTER DATABASE matrixled_restored RENAME TO matrixled'
```

Puis redémarrer, la webapp d'abord. Pour revenir à une ancienne version, changer plutôt `WEBAPP_VERSION` ou
`RENDERER_VERSION` et redéployer.

```bash
docker start "$(matrixled webapp)"
until [ "$(docker inspect --format '{{.State.Health.Status}}' "$(matrixled webapp)")" = healthy ]; do sleep 1; done
docker start "$(matrixled renderer)"
```

Un device dont le token a été régénéré après la sauvegarde retrouve l'ancien : le régénérer, puis flasher la carte.

## Changer le mot de passe de la base

```bash
docker exec -it "$(matrixled postgres)" psql --username=matrixled --command='\password'
```

Donner ensuite la même valeur à `DB_PASSWORD` et redéployer.

## Arrêter

`docker compose down`. Les données restent dans deux volumes, `<projet>_postgres-data` et
`<projet>_renderer-state`. **`docker compose down --volumes` les efface**.

## Journaux et pannes

```bash
docker logs --tail 100 "$(matrixled webapp)"
docker logs --tail 100 "$(matrixled renderer)"
```

| Symptôme | Cause probable |
|----------|----------------|
| `manifest unknown` ou `not found` au déploiement | La version n'existe pas pour ce composant. Sans release, il faut `main` |
| `denied` ou `unauthorized` au déploiement | Les images sont [privées](#choisir-la-version) |
| `network … declared as external, but could not be found` | `TRAEFIK_NETWORK` ne désigne aucun réseau de `docker network ls` |
| `404 page not found`, en texte brut | Traefik n'a pas de route : domaine, point d'entrée ou réseau erroné, ou conteneur pas encore `healthy` |
| Certificat `TRAEFIK DEFAULT CERT` | `TRAEFIK_CERT_RESOLVER` erroné, ou domaine qui ne pointe pas encore vers le serveur : voir le journal de Traefik |
| `password authentication failed` dans le journal de la webapp | `DB_PASSWORD` a changé après la création de la base |
| La webapp redémarre en boucle, avec `PLATFORM_RENDERER_TOKEN is not a renderer token` | Token mal formé : reprendre la commande qui le [génère](#variables) |
| Le domaine du renderer répond `503` | Le renderer n'a encore rien reçu de la plateforme : voir son journal |
| La dalle n'affiche rien | La couleur de son [pixel de statut](../firmware/README.md#pixel-de-statut) dit à quelle étape elle s'arrête |
| Le dashboard s'ouvre de l'extérieur, mais pas depuis le réseau du serveur, ni la dalle | La box ne renvoie pas vers elle-même : y déclarer les deux domaines avec l'adresse locale du serveur |

## Publier une release

Pour qui maintient le dépôt. Un tag git poussé sur un commit de `main` publie un composant, et lui seul :

```bash
git fetch origin
git tag webapp-v1.2.3 origin/main      # ou renderer-v1.2.3, ou webapp-v1.2.3-rc.1
git push origin webapp-v1.2.3
```

Le workflow *Release* passe la CI, essaie l'image avec le `latest` de l'autre composant, pose les tags, puis crée la release
GitHub avec ses notes.

- **Les deux composants ont changé** : pousser les deux tags, le second attend le premier. Si la webapp emploie une nouveauté
  que le renderer doit connaître, publier le renderer d'abord et attendre la fin : le smoke test ne voit pas tous ces cas.
- **Un contrat entre les deux casse** : publier d'abord une version qui accepte l'ancien et le nouveau, retirer l'ancien ensuite.
- **La release échoue** : relancer le job en échec, ou tout le workflow. Une version publiée n'est ni reconstruite ni déplacée.
- **L'autre composant n'a pas encore de release** : son image du même commit sert à l'essai. La release l'attend une vingtaine de
  minutes, le temps que le workflow *Main* la publie.
