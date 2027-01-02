# Direction du matériel et du firmware

> **Ce document donne une direction, pas une spec.** Il dit où vont le matériel et le firmware, et ce qui entre dans la première
> version. Presque rien n'est encore implémenté. Une décision passe dans la spec concernée quand elle est développée, et les
> plus structurantes ont un [ADR](adr/).

## Point de départ

- Matériel testé : MatrixPortal S3 et une dalle HUB75 64×32 au pas de 3 mm (192 × 96 mm).
- Le firmware est figé sur cette carte et cette taille. WiFi, adresse de la plateforme et token sont compilés.
- Le device n'envoie encore rien après l'authentification, et aucun message du protocole ne transporte une interaction.
- Le boîtier (#119) a sa façade imprimée : grille noire et couche diffusante. Le dos, la pose et les ouvertures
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
dos vissé.

**Limite des WS2812B (calculée)** : une LED prend 30 µs sur le fil de données. 16×16 tient 130 images par seconde, 80×16 sur
un seul fil 26, et 64×32 16. Il faut plusieurs fils en parallèle au-delà.

## Faits vérifiés

- **Broches libres de la MatrixPortal S3** : A0 (12), A1 (3), A2 (9), A3 (10), A4 (11), TX (18), RX (8), plus l'I2C du
  connecteur STEMMA QT. Un encodeur cliquable branché directement en prend 3 ; une version I2C n'en prend aucune
  ([brochage](https://learn.adafruit.com/adafruit-matrixportal-s3/pinouts)). Les deux boutons de la carte sont sur 6 et 7.
- **Protomatter reçoit largeur, pins, profondeur et empilement à l'exécution** : un même binaire peut servir plusieurs
  tailles. Son tampon reste en RAM interne, et il gère peu de dalles exotiques
  ([source](https://github.com/adafruit/Adafruit_Protomatter)).
- **ESP32-HUB75-MatrixPanel-DMA** gère plus de dalles et de puces, mais
  [déconseille la MatrixPortal S3 avec le WiFi](https://github.com/mrcodetastic/ESP32-HUB75-MatrixPanel-DMA). D'autres
  cartes peuvent donc demander un second pilote.
- **Rafraîchissement** : 157 Hz mesurés en 64×32 à 5 bits. Estimé, non mesuré : moitié en 128×32 ou 64×64, quart (environ
  40 Hz) en 128×64, ce qui scintillerait.
- **Une image complète en 128×64 ne passe pas** : elle pèse 24 585 octets, et la bibliothèque WebSocket refuse un message de plus
  de 15 Ko ([HARDWARE.md](HARDWARE.md)). En 64×64 et 128×32, elle en pèse 12 297.
- **Autres cartes ESP32-S3 pour HUB75** : Waveshare ESP32-S3-RGB-Matrix, Seengreat, Huidu HD-WF2, Apollo M-1. Trinity et
  Tidbyt ont un ESP32 d'origine, la HD-WF1 un ESP32-S2.
- **Projets comparables** : WLED, Tronbyt et Pixelix publient un binaire par carte ; WLED règle la taille à l'exécution ;
  Pixelix et Tronbyt s'installent depuis un navigateur.
- **Dalles** : 64×32 de 160 × 80 mm (pas 2,5) à 256 × 128 mm (pas 4) ; 64×64 de 160 à 192 mm de côté. De 2,5 à 4 A
  annoncés chacune à 5 V ([tableau](https://www.waveshare.com/rgb-matrix-p4-80x40.htm)).

## Décisions

Cible à long terme, sauf mention contraire.

1. **Public** : des makers. Ils impriment, achètent les composants et suivent un guide, sans coder ni installer PlatformIO.
2. **LED** : HUB75 d'abord. Le firmware est découpé pour accueillir un autre pilote, écrit seulement quand une matrice
   WS2812B sera disponible pour l'essayer.
3. **Plusieurs dalles** : elles forment une seule surface, donc un device et une scène. Pas de zones indépendantes.
4. **Commandes physiques** : encodeur cliquable et boutons poussoirs. Le device envoie l'événement brut, le serveur décide.
   Le potentiomètre est écarté : sa position absolue contredit une valeur changée ailleurs. Les gestes par l'accéléromètre
   ne sont pas retenus.
5. **Effet des commandes** : réglé par appareil, avec des effets par défaut. Une scène pourra plus tard les remplacer.
6. **Configuration** : carte, dalle et limites se déclarent une seule fois, dans le dashboard. L'installation par USB en écrit
   une copie dans la carte, avec le WiFi et le token. Cette copie sert avant toute connexion, puis suit les changements du
   dashboard par le réseau.
7. **Cartes** : une liste courte d'ESP32-S3, la MatrixPortal S3 et une ou deux autres. Une carte n'est annoncée compatible
   qu'après un essai réel.
8. **Surface** : jusqu'à 64×64 et 128×32. Le 128×64 demande de lever la limite de taille des messages,
   puis une mesure du rafraîchissement ou une autre carte.
9. **Composants optionnels à prévoir** : capteur de luminosité et son. Température et présence ne sont pas retenues.
10. **Erreurs** : des pixels de couleur dessinés par la carte, sans texte, pour tenir même sur 8×8. C'est une exception à la
    règle « aucune logique d'affichage dans le device » ([ADR-0036](adr/0036-erreurs-en-pixels.md)).
11. **Coupure** : l'image reste quelques secondes, puis le code d'erreur la remplace.
12. **Matériel et firmware libres** : le chemin recommandé est le firmware du projet, flashé et configuré par l'app, mais il
    n'est pas obligatoire. Un firmware ou un montage personnel est accepté s'il respecte un contrat documenté.
    Le firmware du projet accepte aussi un brochage personnalisé sur ESP32-S3, sans écrire de code.
13. **Dessin des erreurs** : la couleur et la position donnent la famille (WiFi, plateforme, renderer, carte), le nombre de
    pixels donne l'erreur précise.
14. **Poses** : mural, et pied de bureau, si possible à inclinaison réglable. Un objet façon Pixel Bar est un modèle à part,
    possible plus tard.
15. **Câblage des commandes** : modules I2C enfichables conseillés par le guide, câblage direct accepté. Le firmware gère les deux.
16. **Son** : des sons courts, gardés en mémoire par la carte et joués à la demande du serveur. Pas d'audio diffusé. La
    cohabitation de l'ampli avec l'affichage HUB75 reste à vérifier.
17. **Luminosité automatique** : la carte ajuste seule, entre un minimum et un maximum réglés dans le dashboard, et remonte sa
    mesure. La limite de courant l'emporte toujours.
18. **Alimentation** : deux variantes, décrites ci-dessous. La prise USB-C dédiée devient le montage conseillé si l'essai au
    banc réussit ; la carte peut toujours alimenter une petite dalle.
19. **Installation** : par USB depuis le dashboard, qui flashe le firmware puis écrit la configuration. Un point d'accès WiFi
    sur la carte viendra plus tard, pour changer de réseau depuis un téléphone. Reprend #111.
20. **Mises à jour** : par WiFi, lancées d'un clic dans le dashboard, avec signature vérifiée et retour à la version
    précédente en cas d'échec. Reprend #118.
21. **Commandes hors ligne** : sans effet et jamais mises en attente. Seul un appui long reste local, pour ouvrir la
    reconfiguration.
22. **Boîtier** : scripts paramétriques (dalle, carte) et fichiers prêts à imprimer pour les seules combinaisons essayées.
    Façade échangeable, dos commun aux poses murale et pied.
23. **Contrat d'un firmware personnel** : obligatoires, le protocole (connexion, authentification, trames), la luminosité et la
    cadence demandées, une reconnexion espacée et un token jamais affiché. Recommandés : codes d'erreur et état périodique.
    Optionnels : commandes, son, capteur, mises à jour. L'appareil annonce les options qu'il gère, le dashboard masque
    les autres.
24. **Principe** : le moins de logique possible dans la carte. Une fonction n'y va que si elle doit marcher sans serveur ou si
    le réseau la rendrait mauvaise.
25. **Orientation** : réglée dans le dashboard, pour sortir le câble du bon côté. Pas de détection automatique.
26. **Simulateur** : il doit permettre de tout essayer sans matériel, donc aussi l'encodeur et les boutons.
27. **Mire de test** : retenue, pour vérifier câblage, couleurs et enchaînement des dalles après le montage. C'est un état
    temporaire : l'appareil retrouve sa scène quand on la quitte.
28. **Mode nuit** : possible plus tard, décidé par le serveur.
29. **Première version** : pour le matériel de l'auteur (MatrixPortal S3, une dalle 64×32), fiable au quotidien et en boîtier.
    Les choix durables sont faits pour les makers, dont le parcours d'installation vient ensuite.
30. **Pas d'interrupteur** : la dalle reste noire quand la carte est branchée à un ordinateur
    ([ADR-0035](adr/0035-dalle-noire-sur-un-ordinateur.md)).

### Alimentation

Petite dalle : l'USB-C de la carte suffit. Au-delà : un module USB-C Power Delivery qui négocie une tension plus haute, suivi
d'un convertisseur vers 5 V. La carte lit en I2C ce que le chargeur propose et baisse la luminosité en conséquence.

- Le HUSB238 (module Adafruit 5807, adresse 0x08) et l'AP33772S se lisent en I2C.
- Aucun module tout-en-un avec négociation, sortie 5 V à 6 A ou plus et lecture I2C n'a été trouvé : il faut deux modules.
- Calcul avec 90 % de rendement supposé : 6 A à 5 V demandent 33 W au chargeur ; un chargeur de 20 W donne environ 3,6 A.
- **Une seule prise visible** : celle du module. Le port de la carte reste caché dans le boîtier, pour qu'on ne branche pas la
  dalle par erreur sur un port inadapté. Avec la variante simple, seul l'[ADR-0035](adr/0035-dalle-noire-sur-un-ordinateur.md)
  couvre ce cas.
- À vérifier : comportement avec un chargeur qui n'offre que 5 V, courant continu réel et chauffe du convertisseur, alimentation
  de la carte sans conflit quand son propre port USB est branché pour le flash.

## Première version

**Dedans**

- Reconnexion fiable ([#39](https://github.com/smyllet/matrixled-ssr/issues/39)) et état de l'appareil remonté
  ([#42](https://github.com/smyllet/matrixled-ssr/issues/42)).
- Limite de courant ([#121](https://github.com/smyllet/matrixled-ssr/issues/121)), sur l'USB-C de la carte.
- Codes d'erreur en pixels, après quelques secondes d'image figée
  ([#128](https://github.com/smyllet/matrixled-ssr/issues/128)).
- Dalle noire quand la carte est branchée à un ordinateur, et mesure du courant qu'elle tire alors
  ([#127](https://github.com/smyllet/matrixled-ssr/issues/127)).
- Affichage mesuré pendant une rafale réseau, pour décider de la suite de
  [#41](https://github.com/smyllet/matrixled-ssr/issues/41).
- Cause des blocages de la dalle trouvée et corrigée.
- Mire de test, fournie par le serveur
  ([#130](https://github.com/smyllet/matrixled-ssr/issues/130)).
- Orientation 0 ou 180°, appliquée par le serveur et réglée dans le dashboard
  ([#129](https://github.com/smyllet/matrixled-ssr/issues/129)).
- Boîtier de la 64×32 : façade échangeable, dos vissé facile à rouvrir et prêt à recevoir une autre pose, pied à inclinaison fixe
  ([#131](https://github.com/smyllet/matrixled-ssr/issues/131)).
- Réglages toujours compilés dans le firmware.

**Version suivante** : configuration et flash par USB (#111), commandes physiques et leur
équivalent dans le simulateur ([#132](https://github.com/smyllet/matrixled-ssr/issues/132)),
prise USB-C dédiée avec négociation de puissance ([#133](https://github.com/smyllet/matrixled-ssr/issues/133)).

**Plus tard** : mises à jour par WiFi (#118), plusieurs dalles, autres cartes, brochage personnalisé, son,
capteur de luminosité, portrait, pose murale, pied réglable, mode nuit, point d'accès WiFi, WS2812B, modèle façon Pixel Bar.
