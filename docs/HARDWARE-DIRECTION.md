# Direction du matériel et du firmware

> **Document de travail, en cours.** Il consigne une exploration : où va le matériel, puis ce qui entre dans une première
> version. Rien n'y fait autorité tant que ce n'est pas dans la section [Décisions](#décisions). À la fin, les décisions
> partent dans [HARDWARE.md](HARDWARE.md), [GLOSSARY.md](GLOSSARY.md), les [ADR](adr/) et les issues.

## Point de départ

- Matériel testé : MatrixPortal S3 et une dalle HUB75 64×32 au pas de 3 mm (192 × 96 mm).
- Le firmware est figé sur cette carte et cette taille. WiFi, adresse de la plateforme et token sont compilés.
- Le device n'envoie encore rien après l'authentification, et aucun message du protocole ne transporte une interaction.
- Le boîtier (#119) a sa façade imprimée : grille noire et couche diffusante. Le fond, le support et les ouvertures
  restent à dessiner.
- Issues liées : #10, #39, #41, #42, #111, #118, #121.

## Modèles étudiés

Les deux emploient des **LED adressables WS2812B**, que [ADR-0005](adr/0005-hub75-dabord.md) écarte pour l'instant.

| | [Panneau 16×16 aryo::node](https://makerworld.com/en/models/3502183) | [Pixel Bar](https://makerworld.com/en/models/3200487) |
|---|---|---|
| LED | Matrice souple 16×16 du commerce, environ 16 × 16 cm | 80×16 en LED de 1 mm, sur un circuit imprimé fait pour le projet |
| Carte | ESP32 avec WLED, ou carte du créateur, pas encore en vente | FireBeetle 2 ESP32-S3 |
| Alimentation | USB-C, 3 A conseillés pour la pleine luminosité | Batterie 5 200 mAh, recharge en USB-C, interrupteur |
| Interaction | Aucune sur l'objet | Encodeur rotatif sur le dessus |
| Pose | Mur | Bureau |
| Points forts | Deux façades interchangeables à la main (grille nette ou diffusion lisse), électronique cachée, composants courants, montage sans soudure | Objet fini et compact, gros bouton central, pièces vissées et démontables, grille en deux couleurs avec un seul changement de filament |
| Points faibles | Façade tenue par friction, trop lâche sur certaines imprimantes ; logement trop petit pour une carte de développement ; composants tenus au ruban adhésif ; basse résolution | Matrice à faire fabriquer, donc difficile à reproduire ; dissipateurs nécessaires ; aucun avis d'un autre constructeur trouvé ; licence non commerciale |

À reprendre : façade amovible sans outil mais avec de vrais clips, place pour plusieurs cartes, gros encodeur accessible,
fond vissé.

**Limite des WS2812B (calculée)** : une LED prend 30 µs sur le fil de données. 16×16 tient 130 images par seconde, 80×16 sur
un seul fil 26, et 64×32 16. Il faut plusieurs fils en parallèle au-delà.

## Décisions

Aucune pour l'instant.

## Questions ouvertes

Public visé, technologies de LED, formes de l'objet, interactions, capteurs et son, plusieurs dalles, alimentation, méthode de
configuration, mises à jour.
