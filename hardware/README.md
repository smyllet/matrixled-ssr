# Boîtier

Les pièces à imprimer pour la dalle, écrites en code pour rester versionnées et modifiables. Le boîtier n'existe pas
encore : ce dossier contient les **échantillons de façade**, qui ont servi à choisir le rendu des pixels, et la **façade
complète** qui en découle.

Matériel visé : dalle Waveshare P3-6432-2121-16S-D1.0 (192 × 96 × 14,5 mm, une LED tous les 3 mm) et Adafruit
MatrixPortal S3. Imprimante de référence : Bambu Lab A1 avec AMS, buse de 0,4 mm.

## Générer

Demande [uv](https://docs.astral.sh/uv/), qui installe CadQuery tout seul :

```bash
cd hardware
uv run coupons.py    # les échantillons
uv run front.py      # la façade complète et sa bande de contrôle
```

`build/` reçoit `coupons-1.3mf` à `coupons-3.3mf`, trois séries de quatre échantillons à imprimer, et un fichier STEP par
échantillon, à ouvrir dans un logiciel de CAO ; `front.py` y ajoute `strip.3mf` et `front.3mf`. Ce dossier est
ignoré par git.

## Les échantillons

Chacun couvre 15 × 15 pixels, dans un coin de la dalle : les quatre d'une série tiennent dessus en même temps. Une
couche claire diffuse la lumière, une grille noire sépare les pixels, et les deux sont imprimées ensemble : il ne reste
aucun jour entre elles. Les encoches sur le côté, par groupes de cinq, donnent le numéro.

**Série 1**, parois de 0,5 mm :

| Encoches | Profondeur de la grille | Couche claire |
|----------|-------------------------|---------------|
| 1 | 3 mm | 0,2 mm |
| 2 | 3 mm | 0,4 mm |
| 3 | 5 mm | 0,2 mm |
| 4 | 5 mm | 0,4 mm |

Le **2** est le meilleur : il diffuse bien et reste lumineux. Mais la grille se voit trop et les pixels paraissent petits,
car les parois noires touchent la couche claire.

**Série 2**, à partir du 2, avec une grille de 3 mm et des parois de 0,42 mm. Le haut des parois peut être clair lui
aussi : la lumière s'étale alors au-dessus d'elles, juste derrière la façade, et le noir la bloque plus bas.

| Encoches | Couche claire | Haut clair des parois |
|----------|---------------|-----------------------|
| 5 | 0,4 mm | aucun |
| 6 | 0,4 mm | 0,6 mm |
| 7 | 0,4 mm | 1,2 mm |
| 8 | 0,6 mm | 0,6 mm |

Le **6** est retenu : la grille se voit peu et les pixels restent assez nets. Sur le 5, la grille se voit trop. Le 7
commence à être flou, et le 8 l'est franchement : plus il y a de matière claire devant le noir, plus les pixels se
mélangent.

**Série 3**, autour du 6 : une version plus nette, et la teinte de l'écran éteint. Grille et parois comme dans la série 2.

| Encoches | Couche claire | Haut clair des parois | Filament clair |
|----------|---------------|-----------------------|----------------|
| 9 | 0,2 mm | 0,6 mm | blanc |
| 10 | 0,4 mm | 0,4 mm | blanc |
| 11 | 0,4 mm | 0,6 mm | gris |
| 12 | 0,2 mm | 0,6 mm | gris |

Le **12** est retenu : le point de la LED ne se voit plus, chaque pixel est un carré uniforme, avec un aspect dessiné.

Les 11 et 12 de la première impression n'ont que dix encoches, faute de place. Le 12 est le gris le moins haut :
7,2 mm au lieu de 7,4.

## La façade complète

`front.py` étend l'échantillon 12 aux 64 × 32 pixels et l'entoure d'un bord noir d'environ 2 mm, qui descend de 4 mm sur
les côtés de la dalle. Le jeu est de 0,4 mm tout autour, pour qu'une pièce rétrécie de 0,3 % entre encore.

Entre une paroi et une LED, il n'y a que 0,22 mm. Sur 192 mm, un tel retrait décale déjà les bords de 0,3 mm quand la
pièce est centrée. D'où deux impressions :

1. **`strip.3mf`**, la bande de contrôle : deux rangées de la grille, tout en noir, sans couche claire. La poser sur un
   long bord de la dalle et regarder les LED au travers, aux deux bouts et au milieu. Elles doivent être centrées dans
   leurs cellules. Si elles se décalent vers les bouts, corriger l'échelle en X et en Y dans le logiciel d'impression
   (100,3 % pour un retrait de 0,3 %) et recommencer.
2. **`front.3mf`**, la façade, avec la même échelle et le même filament noir.

La bande a été imprimée et essayée : l'alignement est bon.

La première façade aussi : le rendu est bon, mais des rangées entières de la grille ne se voyaient pas de face. Ses parois
faisaient 0,42 mm, exactement la largeur de ligne de Bambu Studio. Son générateur de parois **classique**, celui par
défaut, sautait alors celles que les arrondis rendaient à peine trop fines, dans les trois couches claires seulement. Le
noir, au-dessus, était imprimé dans le vide : de dos, rien ne manquait. Les parois font maintenant 0,45 mm, et Bambu Studio
les trace toutes, en classique comme en Arachne.

Cette façade sert à valider le rendu sur toute la dalle : elle s'emboîte, mais rien ne la retient. Dans le boîtier, ses
côtés dépasseront l'arrière de la dalle et se clipseront sur le fond, lui-même vissé aux inserts de la dalle. La partie
souple des clips sera sur le fond, en PETG, moins cassant que le PLA. Il faut d'abord mesurer la dalle : dimensions
réelles, position et filetage des inserts, hauteur de ce qui dépasse à l'arrière.

## Imprimer

1. Ouvrir le fichier. Chaque échantillon, comme la façade, est un objet de deux pièces : donner le filament **clair** à
   `diffuser white` ou `diffuser gray` et le **noir** à `grid`. Les deux doivent être de la même matière : le PETG se
   décolle du PLA.
2. Buse de 0,4, couches de **0,2 mm, première couche comprise**, générateur de parois **Arachne**, sans support. Pour la façade,
   Bambu Studio annonce alors environ 1 h au lieu de 3.
3. Garder l'orientation du fichier : la face visible est contre le plateau et en prend la texture.
4. Dans l'aperçu, vérifier que les parois apparaissent toutes, **dans les couches claires 2 à 4 aussi**, et que la première couche est
   entièrement claire, sauf le bord de la façade complète, noir dès le plateau. Du noir ailleurs sur la première couche veut dire que le logiciel a séparé les deux pièces et posé la
   grille sur le plateau, comme le fait PrusaSlicer.

### Affiner

Défauts vus sur la série 2, une fois éclairée, et réglages à essayer. Aucun n'est encore vérifié.

| Défaut | Cause probable | À essayer |
|--------|----------------|-----------|
| Points brillants dans les pixels | Petits trous entre les lignes de la couche claire | Calibrer le débit du filament clair ; ralentir la première couche |
| Taches noires, parois épaissies par endroits | Le noir coule ou file en passant d'une paroi à l'autre | Sécher le filament noir ; ralentir les parois ; éviter de traverser les parois |
| Pixels plus sombres que leurs voisins | Du noir resté dans la buse au retour du clair | Augmenter la purge du noir vers le clair ; garder la tour de purge |

## Comparer

1. Afficher une image sur la dalle.
2. Accrocher un échantillon par coin, grille contre les LED : le rebord en L se cale sur les deux bords de la dalle. Le
   tourner selon le coin.
3. Vérifier qu'il plaque partout. S'il bascule ou force, la grille appuie sur les LED : ne pas appuyer, et noter où.
4. Regarder à la distance d'usage, de jour et dans le noir :
   - le carré est-il uniforme, ou le point de la LED se voit-il encore ?
   - la couleur déborde-t-elle sur le pixel voisin ?
   - la luminosité suffit-elle ?
   - de quoi a l'air l'écran éteint ?

Le meilleur est ensuite à regarder derrière un film fumé.
