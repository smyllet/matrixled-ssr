#include <device_core/display.h>
#include <unity.h>

using namespace device_core;

void setUp() {}
void tearDown() {}

static void test_85_5_brightness_scales_a_channel() {
  for (int channel = 0; channel <= 255; channel++) {
    TEST_ASSERT_EQUAL_UINT8(0, applyBrightness(channel, 0));
    TEST_ASSERT_EQUAL_UINT8(channel, applyBrightness(channel, 255));
  }
  TEST_ASSERT_EQUAL_UINT8(128, applyBrightness(255, 128));
  TEST_ASSERT_EQUAL_UINT8(50, applyBrightness(100, 128));
}

static void test_85_5_rgb565_places_each_channel() {
  TEST_ASSERT_EQUAL_HEX16(0xf800, toRgb565(255, 0, 0));
  TEST_ASSERT_EQUAL_HEX16(0x07e0, toRgb565(0, 255, 0));
  TEST_ASSERT_EQUAL_HEX16(0x001f, toRgb565(0, 0, 255));
  TEST_ASSERT_EQUAL_HEX16(0x0821, toRgb565(8, 4, 8));
}

static void test_85_5_brightness_applies_before_the_reduction() {
  const uint8_t pixel[] = {15, 15, 15};
  uint16_t canvas = 0xffff;
  // 15 becomes 8. Reduced to RGB565 first, the channels would be worth 8, 12 and 8,
  // then 4, 6 and 4: red and blue would go dark.
  drawPixels(pixel, 1, 128, &canvas);
  TEST_ASSERT_EQUAL_HEX16(toRgb565(8, 8, 8), canvas);
}

static void test_85_5_pixels_keep_their_order() {
  const uint8_t pixels[] = {255, 0, 0, 0, 255, 0, 0, 0, 255};
  uint16_t canvas[4] = {0, 0, 0, 0xbeef};
  drawPixels(pixels, 3, 255, canvas);
  const uint16_t expected[] = {0xf800, 0x07e0, 0x001f, 0xbeef};
  TEST_ASSERT_EQUAL_HEX16_ARRAY(expected, canvas, 4);
}

static void test_85_4_pattern_shows_three_bands_and_four_corners() {
  uint16_t canvas[64 * 32];
  drawTestPattern(64, 32, 255, canvas);
  const auto at = [&](int x, int y) { return canvas[y * 64 + x]; };

  TEST_ASSERT_EQUAL_HEX16(0xf800, at(10, 16));
  TEST_ASSERT_EQUAL_HEX16(0x07e0, at(32, 16));
  TEST_ASSERT_EQUAL_HEX16(0x001f, at(53, 16));

  TEST_ASSERT_EQUAL_HEX16(0xffff, at(0, 0));
  TEST_ASSERT_EQUAL_HEX16(0xffe0, at(63, 0));
  TEST_ASSERT_EQUAL_HEX16(0x07ff, at(0, 31));
  TEST_ASSERT_EQUAL_HEX16(0xf81f, at(63, 31));

  TEST_ASSERT_EQUAL_HEX16(0xffff, at(2, 2));
  TEST_ASSERT_EQUAL_HEX16(0xf800, at(3, 3));
}

static void test_85_4_pattern_can_be_dimmed() {
  uint16_t canvas[64 * 32];
  drawTestPattern(64, 32, 64, canvas);
  TEST_ASSERT_EQUAL_HEX16(toRgb565(64, 64, 64), canvas[0]);
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_85_4_pattern_shows_three_bands_and_four_corners);
  RUN_TEST(test_85_4_pattern_can_be_dimmed);
  RUN_TEST(test_85_5_brightness_scales_a_channel);
  RUN_TEST(test_85_5_rgb565_places_each_channel);
  RUN_TEST(test_85_5_brightness_applies_before_the_reduction);
  RUN_TEST(test_85_5_pixels_keep_their_order);
  return UNITY_END();
}
