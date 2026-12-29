// What goes from protocol pixels (RGB888) to the canvas of the panel (RGB565).
#pragma once

#include <cstddef>
#include <cstdint>

namespace device_core {

uint8_t applyBrightness(uint8_t channel, uint8_t brightness);

uint16_t toRgb565(uint8_t red, uint8_t green, uint8_t blue);

// Brightness applies to the 8-bit channels, before the reduction to RGB565.
void drawPixels(const uint8_t *rgb888, size_t pixelCount, uint8_t brightness, uint16_t *canvas);

// Three vertical bands, red, green and blue from left to right, and a 3x3 square
// in each corner: white top left, yellow top right, cyan bottom left, magenta
// bottom right. Swapped channels or a rotated panel both show.
void drawTestPattern(uint16_t width, uint16_t height, uint8_t brightness, uint16_t *canvas);

}  // namespace device_core
