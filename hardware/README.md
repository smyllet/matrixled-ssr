# Boîtier

Les pièces à imprimer pour la dalle, écrites en code pour rester versionnées et modifiables. Le boîtier n'existe pas
encore : ce dossier ne contient que les **échantillons de façade**, qui servent à choisir le rendu des pixels.

Matériel visé : dalle Waveshare P3-6432-2121-16S-D1.0 (192 × 96 × 14,5 mm, une LED tous les 3 mm) et Adafruit
MatrixPortal S3. Imprimante de référence : Bambu Lab A1 avec AMS, buse de 0,4 mm.

## Générer

Demande [uv](https://docs.astral.sh/uv/), qui installe CadQuery tout seul :

```bash
cd hardware
uv run coupons.py
```

`build/` reçoit `coupons-1.3mf` et `coupons-2.3mf`, deux séries de quatre échantillons à imprimer, et un fichier STEP par
échantillon, à ouvrir dans un logiciel de CAO. Ce dossier est ignoré par git.

## Les échantillons

Chacun couvre 15 × 15 pixels, dans un coin de la dalle : les quatre d'une série tiennent dessus en même temps. Une
couche claire diffuse la lumière, une grille noire sépare les pixels, et les deux sont imprimées ensemble : il ne reste
aucun jour entre elles. Les encoches sur le côté donnent le numéro.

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

## Imprimer

1. Ouvrir le fichier de la série. Il contient quatre objets de deux pièces chacun : donner le filament **clair** à
   `diffuser` et le **noir** à `grid`.
2. Buse de 0,4, couches de **0,2 mm, première couche comprise**, générateur de parois **Arachne**, sans support.
3. Garder l'orientation du fichier : la face visible est contre le plateau et en prend la texture.
4. Dans l'aperçu, vérifier que les parois de la grille apparaissent toutes, en une ligne, et que la première couche est
   entièrement claire. Du noir sur la première couche veut dire que le logiciel a séparé les deux pièces et posé la
   grille sur le plateau, comme le fait PrusaSlicer.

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

Le meilleur est ensuite à réimprimer avec un filament gris ou translucide, et à regarder derrière un film fumé.
