# ADR-0034 — La carte se configure par USB, depuis le dashboard

**Statut** : Accepté — 2026-12-31

## Contexte

Le WiFi, l'adresse de la plateforme et le token sont compilés dans le firmware. En changer un demande PlatformIO, et le
fichier compilé contient des secrets : il ne peut pas être publié, ni servi pour une mise à jour par le réseau.

[ADR-0009](0009-bootstrap-par-redirection.md) avait écarté un portail de configuration WiFi « pour l'instant », faute de
firmware.

## Décision

**Le dashboard configure la carte par son port USB, avec l'API Web Serial du navigateur.** L'utilisateur branche la carte,
choisit son réseau, et le dashboard écrit les réglages.

- **La flash est la seule source des réglages.** Le firmware compilé n'en contient aucun.
- **La carte écoute l'USB en permanence.** Il n'y a ni mode à ouvrir, ni bouton, ni délai.
- **Le token n'est régénéré que si la carte n'a pas déjà celui du device.** Changer de WiFi laisse le token en place.
  L'utilisateur confirme la régénération, comme le veut [ADR-0021](0021-credential-du-simulateur-par-rotation.md).
- **Les réglages sont essayés par la carte avant d'être enregistrés.** L'utilisateur peut enregistrer malgré un échec.

Les messages et le parcours sont dans [PROTOCOL-USB.md](../PROTOCOL-USB.md).

## Alternatives écartées

**Un point d'accès WiFi ouvert par la carte.** Il marche depuis un téléphone, sans câble. Mais l'utilisateur doit quitter son
réseau, et le téléphone peut abandonner un point d'accès sans Internet. La page servie par la carte ne connaît pas la session
du dashboard : il faudrait y recopier un token de 81 caractères. Il pourra s'ajouter plus tard, avec les mêmes réglages en flash.

**Le Bluetooth.** Il évite le câble et garde la page du dashboard. Mais il ajoute une pile radio à un firmware qui partage déjà
la sienne avec un flux WiFi, et Web Bluetooth demande lui aussi un navigateur compatible.

**Garder `settings.h` comme valeurs par défaut.** Le développement ne changerait pas. Mais il y aurait deux sources, et un
firmware compilé qui peut encore contenir un secret.

**Toujours régénérer le token.** Le parcours serait unique. Mais changer de WiFi demanderait que le renderer soit en ligne, et
couperait le device si la suite échoue.

## Conséquences

- **La configuration demande un navigateur qui offre Web Serial**, comme Chrome ou Edge sur ordinateur, et une page en
  `https://` ou sur `localhost`. Il n'y a pas d'autre voie : sans lui, la carte ne se configure pas.
- Le port ne sert qu'à un programme à la fois : le moniteur série doit être fermé pendant la configuration.
- Une carte déjà flashée avec des réglages compilés est à configurer une fois après sa mise à jour.
- **Qui a la carte en main a ses secrets.** Le protocole USB ne les rend pas, mais la flash n'est pas chiffrée, et une adresse
  de plateforme modifiée recevrait le token. C'était déjà vrai des réglages compilés.
- [ADR-0009](0009-bootstrap-par-redirection.md) reste en vigueur, sauf l'origine des réglages : la carte n'est plus flashée
  avec eux.
