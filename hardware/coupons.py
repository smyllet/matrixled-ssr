# /// script
# requires-python = ">=3.11,<3.14"
# dependencies = ["cadquery==2.6.1"]
# ///
"""Test coupons for the pixel front of the panel.

Each coupon covers a corner of 15x15 pixels: a thin light layer that diffuses, and a
black grid behind it, printed together, visible face on the bed. A lip on two sides
hooks onto the corner of the panel, so that the grid lines up with the LEDs.

The top of the walls can be light too: this collar lets each pixel spread over the
walls just behind the front, while the black part below still stops the light.

    uv run coupons.py    # writes build/
"""

import zipfile
from dataclasses import dataclass
from pathlib import Path

import cadquery as cq

# Panel: Waveshare P3-6432-2121-16S-D1.0. All lengths are in millimetres.
PITCH = 3.0
LED = 2.1

PIXELS = 15  # not 16: the last wall goes past the last pixel, so two would not fit in the height
LIP = 1.6
LIP_DEPTH = 4.0  # how far the lip goes down the side of the panel
CLEARANCE = 0.15  # between the lip and the side of the panel
LAYER = 0.2
SPACING = 10.0

SIZE = PIXELS * PITCH
OUT = Path(__file__).parent / "build"


COLOURS = {"white": "#FFFFFF", "black": "#000000", "gray": "#A0A0A0"}


@dataclass(frozen=True)
class Coupon:
    number: int  # as many notches on the side of the coupon
    grid: float  # depth of the grid, from the panel to the diffuser, collar included
    diffuser: float
    wall: float = 0.5  # a single line of a 0.4 nozzle
    collar: float = 0.0  # height of the light part of the walls, against the diffuser
    tint: str = "white"  # filament of the diffuser, a key of COLOURS


SERIES = {
    1: [
        Coupon(1, grid=3.0, diffuser=0.2),
        Coupon(2, grid=3.0, diffuser=0.4),
        Coupon(3, grid=5.0, diffuser=0.2),
        Coupon(4, grid=5.0, diffuser=0.4),
    ],
    2: [
        Coupon(5, grid=3.0, diffuser=0.4, wall=0.42),
        Coupon(6, grid=3.0, diffuser=0.4, wall=0.42, collar=0.6),
        Coupon(7, grid=3.0, diffuser=0.4, wall=0.42, collar=1.2),
        Coupon(8, grid=3.0, diffuser=0.6, wall=0.42, collar=0.6),
    ],
    3: [
        Coupon(9, grid=3.0, diffuser=0.2, wall=0.42, collar=0.6),
        Coupon(10, grid=3.0, diffuser=0.4, wall=0.42, collar=0.4),
        Coupon(11, grid=3.0, diffuser=0.4, wall=0.42, collar=0.6, tint="gray"),
        Coupon(12, grid=3.0, diffuser=0.2, wall=0.42, collar=0.6, tint="gray"),
    ],
}


def box(x0, y0, z0, x1, y1, z1):
    return cq.Workplane("XY").box(x1 - x0, y1 - y0, z1 - z0, centered=False).translate((x0, y0, z0))


def build(coupon):
    """Returns the diffuser and the grid. The origin is the corner of the panel."""
    low = -CLEARANCE - LIP
    high = SIZE + coupon.wall / 2
    back = coupon.diffuser + coupon.grid  # where the panel rests
    top = back + LIP_DEPTH

    diffuser = box(low, low, 0, high, high, coupon.diffuser)

    grid = box(low, low, coupon.diffuser, high, high, back)
    cells = (
        cq.Workplane("XY", origin=(SIZE / 2, SIZE / 2, coupon.diffuser))
        .rarray(PITCH, PITCH, PIXELS, PIXELS)
        .rect(PITCH - coupon.wall, PITCH - coupon.wall)
        .extrude(coupon.grid)
    )
    if coupon.collar:
        edge = -coupon.wall / 2  # the lip stays black
        collar = box(edge, edge, coupon.diffuser, high, high, coupon.diffuser + coupon.collar)
        grid = grid.cut(collar)
        diffuser = diffuser.union(collar.cut(cells))
    grid = grid.cut(cells)
    grid = grid.union(box(low, low, back, -CLEARANCE, high, top))
    grid = grid.union(box(low, low, back, high, -CLEARANCE, top))

    for i in range(coupon.number):
        x = 4 + 2.5 * i + 1.5 * (i // 5)  # in groups of five, easier to count
        assert x + 1.5 < high, "the notches do not fit on the side"
        notch = box(x, low - 1, 0, x + 1.5, low + 0.8, top)
        diffuser = diffuser.cut(notch)
        grid = grid.cut(notch)

    return diffuser, grid


def check(coupon, diffuser, grid):
    assert PITCH - coupon.wall > LED, "the walls would rest on the LEDs"
    for depth in (coupon.grid, coupon.diffuser, coupon.collar):
        assert abs(depth / LAYER - round(depth / LAYER)) < 1e-6, "not a whole number of layers"
    for part in (diffuser, grid):
        assert part.val().isValid() and part.solids().size() == 1
    assert diffuser.intersect(grid).val() is None or diffuser.intersect(grid).val().Volume() < 1e-6


def mesh_xml(number, shape, colour, offset):
    vertices, triangles = shape.val().tessellate(0.01)
    # OpenCASCADE repeats the vertices of each face: merge them, or the mesh is not closed.
    index, merged = {}, []
    for v in vertices:
        key = (round(v.x + offset[0], 4), round(v.y + offset[1], 4), round(v.z, 4))
        merged.append(index.setdefault(key, len(index)))
    faces = [tuple(merged[i] for i in t) for t in triangles]
    faces = [f for f in faces if len(set(f)) == 3]

    edges = {}
    for a, b, c in faces:
        for edge in ((a, b), (b, c), (c, a)):
            edges[edge] = edges.get(edge, 0) + 1
    assert all(n == 1 and edges.get((b, a)) == 1 for (a, b), n in edges.items()), "open mesh"

    name = "grid" if colour == "black" else f"diffuser {colour}"
    return "".join(
        [
            f'<object id="{number}" name="{name}" type="model" pid="1" pindex="{list(COLOURS).index(colour)}"><mesh><vertices>',
            *(f'<vertex x="{x}" y="{y}" z="{z}"/>' for x, y, z in index),
            "</vertices><triangles>",
            *(f'<triangle v1="{a}" v2="{b}" v3="{c}"/>' for a, b, c in faces),
            "</triangles></mesh></object>",
        ]
    )


def write_3mf(path, parts):
    """One object per part, made of a diffuser, if any, and a grid, so that each takes its filament.

    A part is (name, tint, diffuser or None, grid, offset on the plate).
    """
    objects, items = [], []
    for i, (name, tint, diffuser, grid, offset) in enumerate(parts):
        first = 10 * (i + 1)
        meshes = [(diffuser, tint), (grid, "black")] if diffuser else [(grid, "black")]
        for j, (shape, colour) in enumerate(meshes):
            objects.append(mesh_xml(first + j, shape, colour, offset))
        components = "".join(f'<component objectid="{first + j}"/>' for j in range(len(meshes)))
        objects.append(
            f'<object id="{first + 2}" name="{name}" type="model"><components>{components}</components></object>'
        )
        items.append(f'<item objectid="{first + 2}"/>')

    bases = "".join(f'<base name="{name}" displaycolor="{value}"/>' for name, value in COLOURS.items())
    model = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<model unit="millimeter" xml:lang="en-US"'
        ' xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources>'
        '<basematerials id="1">'
        f"{bases}"
        '</basematerials>'
        f"{''.join(objects)}</resources><build>{''.join(items)}</build></model>"
    )
    types = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
        '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
        '<Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/></Types>'
    )
    rels = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Target="/3D/3dmodel.model" Id="rel0"'
        ' Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>'
    )
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("[Content_Types].xml", types)
        archive.writestr("_rels/.rels", rels)
        archive.writestr("3D/3dmodel.model", model)


def main():
    OUT.mkdir(exist_ok=True)
    for series, coupons in SERIES.items():
        parts = []
        for i, coupon in enumerate(coupons):
            diffuser, grid = build(coupon)
            check(coupon, diffuser, grid)
            name = f"{coupon.number} - grid {coupon.grid} - diffuser {coupon.diffuser} - collar {coupon.collar}"
            step = SIZE + SPACING
            parts.append((name, coupon.tint, diffuser, grid, (40 + step * (i % 2), 40 + step * (i // 2))))

            assembly = cq.Assembly(name=f"coupon-{coupon.number}")
            assembly.add(diffuser, name="diffuser", color=cq.Color(coupon.tint))
            assembly.add(grid, name="grid", color=cq.Color("black"))
            assembly.export(str(OUT / f"coupon-{coupon.number}.step"))
        write_3mf(OUT / f"coupons-{series}.3mf", parts)
    print(f"{len(SERIES)} series written to {OUT}")


if __name__ == "__main__":
    main()
