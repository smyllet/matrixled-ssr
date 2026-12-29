#include "display.h"

namespace device_core {

namespace {

constexpr uint16_t kCornerSize = 3;

struct Color {
  uint8_t red, green, blue;
};

Color testPatternColor(uint16_t x, uint16_t y, uint16_t width, uint16_t height) {
  const bool left = x < kCornerSize;
  const bool right = x >= width - kCornerSize;
  const bool top = y < kCornerSize;
  const bool bottom = y >= height - kCornerSize;

  if (top && left) return {255, 255, 255};
  if (top && right) return {255, 255, 0};
  if (bottom && left) return {0, 255, 255};
  if (bottom && right) return {255, 0, 255};

  switch (x * 3 / width) {
    case 0: return {255, 0, 0};
    case 1: return {0, 255, 0};
    default: return {0, 0, 255};
  }
}

}  // namespace

uint8_t applyBrightness(uint8_t channel, uint8_t brightness) {
  return static_cast<uint8_t>((channel * brightness + 127) / 255);
}

uint16_t toRgb565(uint8_t red, uint8_t green, uint8_t blue) {
  return static_cast<uint16_t>(((red >> 3) << 11) | ((green >> 2) << 5) | (blue >> 3));
}

void drawPixels(const uint8_t *rgb888, size_t pixelCount, uint8_t brightness, uint16_t *canvas) {
  for (size_t i = 0; i < pixelCount; i++, rgb888 += 3) {
    canvas[i] = toRgb565(applyBrightness(rgb888[0], brightness),
                         applyBrightness(rgb888[1], brightness),
                         applyBrightness(rgb888[2], brightness));
  }
}

void drawTestPattern(uint16_t width, uint16_t height, uint8_t brightness, uint16_t *canvas) {
  for (uint16_t y = 0; y < height; y++) {
    for (uint16_t x = 0; x < width; x++) {
      const Color color = testPatternColor(x, y, width, height);
      const uint8_t rgb888[] = {color.red, color.green, color.blue};
      drawPixels(rgb888, 1, brightness, canvas + y * width + x);
    }
  }
}

}  // namespace device_core
