# /// script
# requires-python = ">=3.11,<3.14"
# dependencies = ["cadquery==2.6.1"]
# ///
"""Front of the whole panel, from the coupon that was chosen, and a strip to check its alignment.

The strip is the black grid alone, two pixels high and as long as the panel: with no
diffuser, the LEDs show through the cells, and so does any shrinkage of the print.

    uv run front.py    # writes build/
"""

from dataclasses import replace

import cadquery as cq

from coupons import LED, LIP_DEPTH, OUT, PITCH, SERIES, write_3mf

COLUMNS, ROWS = 64, 32
STRIP_ROWS = 2

# Thicker than the coupon: at 0.42 mm, exactly the line width of Bambu Studio, its classic wall
# generator drops whole rows of light walls to rounding errors.
CHOSEN = replace(next(c for c in SERIES[3] if c.number == 12), wall=0.45)
CLEARANCE = 0.4  # around the panel: a print 0.3 % too small must still slide over 192 mm
RIM = 1.8  # thickness of the black rim; with the clearance, a border of about 2 mm

PLATE = 256.0  # Bambu Lab A1


def plate(x0, y0, x1, y1, z0, z1):
    """A box from corner to corner, as a base to cut cells in."""
    return cq.Workplane("XY", origin=((x0 + x1) / 2, (y0 + y1) / 2, z0)).rect(x1 - x0, y1 - y0), z1 - z0


def lattice(rows, z0, z1):
    """The walls around the cells, drawn with their holes: far faster than cutting 2048 boxes."""
    half = CHOSEN.wall / 2
    sketch, height = plate(-half, -half, COLUMNS * PITCH + half, rows * PITCH + half, z0, z1)
    return sketch.rarray(PITCH, PITCH, COLUMNS, rows).rect(PITCH - CHOSEN.wall, PITCH - CHOSEN.wall).extrude(height)


def box(x0, y0, x1, y1, z0, z1):
    sketch, height = plate(x0, y0, x1, y1, z0, z1)
    return sketch.extrude(height)


def rim(rows, z0, back, open_top):
    """The black border, which goes down the sides of the panel. Open on one side for the strip."""
    half = CHOSEN.wall / 2
    width, height = COLUMNS * PITCH, rows * PITCH
    low, right = -CLEARANCE - RIM, width + CLEARANCE + RIM
    high = height + half if open_top else height + CLEARANCE + RIM
    outer = box(low, low, right, high, z0, back + LIP_DEPTH)
    light = box(-half, -half, width + half, height + half, z0, back)
    inside = box(-CLEARANCE, -CLEARANCE, width + CLEARANCE, high if open_top else height + CLEARANCE, back, back + LIP_DEPTH)
    return outer.cut(light).cut(inside)


def front():
    half = CHOSEN.wall / 2
    black = CHOSEN.diffuser + CHOSEN.collar
    back = CHOSEN.diffuser + CHOSEN.grid
    diffuser = box(-half, -half, COLUMNS * PITCH + half, ROWS * PITCH + half, 0, CHOSEN.diffuser)
    diffuser = diffuser.union(lattice(ROWS, CHOSEN.diffuser, black))
    grid = rim(ROWS, 0, back, open_top=False).union(lattice(ROWS, black, back))
    return diffuser, grid


def strip():
    return rim(STRIP_ROWS, 0, CHOSEN.grid, open_top=True).union(lattice(STRIP_ROWS, 0, CHOSEN.grid))


def check(*parts):
    assert PITCH - CHOSEN.wall > LED, "the walls would rest on the LEDs"
    for part in parts:
        assert part.val().isValid() and part.solids().size() == 1
        bounds = part.val().BoundingBox()
        assert max(bounds.xlen, bounds.ylen) < PLATE, "larger than the plate"


def main():
    OUT.mkdir(exist_ok=True)
    diffuser, grid = front()
    alignment = strip()
    check(diffuser, grid, alignment)

    offset = ((PLATE - COLUMNS * PITCH) / 2, (PLATE - ROWS * PITCH) / 2)
    write_3mf(OUT / "front.3mf", [("front", CHOSEN.tint, diffuser, grid, offset)])
    write_3mf(OUT / "strip.3mf", [("alignment strip", CHOSEN.tint, None, alignment, offset)])
    print(f"front and strip written to {OUT}")


if __name__ == "__main__":
    main()
