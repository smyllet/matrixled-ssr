#include <device_core/display.h>
#include <device_core/session.h>
#include <unity.h>

#include <algorithm>
#include <vector>

using namespace device_core;

using Bytes = std::vector<uint8_t>;

constexpr uint16_t kUntouched = 0xbeef;

static Session session;
static uint16_t canvas[kPanelPixels];

void setUp() {
  session.open();
  std::fill(std::begin(canvas), std::end(canvas), kUntouched);
}
void tearDown() {}

static Bytes config(uint8_t brightness, uint16_t width = 64, uint16_t height = 32) {
  return {0x02, 1, uint8_t(width), uint8_t(width >> 8), uint8_t(height), uint8_t(height >> 8),
          brightness, 30, 10, 0};
}

// Every pixel is (200, 100, 50).
static Bytes frame(uint16_t width = 64, uint16_t height = 32) {
  Bytes bytes = {0x03, 0, 0, 0, 0, uint8_t(width), uint8_t(width >> 8), uint8_t(height),
                 uint8_t(height >> 8)};
  for (int i = 0; i < width * height; i++) bytes.insert(bytes.end(), {200, 100, 50});
  return bytes;
}

struct Pixel {
  uint16_t index;
  uint8_t red, green, blue;
};

static Bytes delta(const std::vector<Pixel> &pixels) {
  Bytes bytes = {0x04, 1, 0, 0, 0, uint8_t(pixels.size()), uint8_t(pixels.size() >> 8)};
  for (const Pixel &pixel : pixels) {
    bytes.insert(bytes.end(), {uint8_t(pixel.index), uint8_t(pixel.index >> 8), pixel.red,
                               pixel.green, pixel.blue});
  }
  return bytes;
}

static Outcome receive(const Bytes &bytes) {
  return session.receive(bytes.data(), bytes.size(), canvas);
}

static void assertCanvas(uint16_t color) {
  TEST_ASSERT_EACH_EQUAL_HEX16(color, canvas, kPanelPixels);
}

static void assertRejected(Reject reason, const Bytes &bytes, uint16_t color = kUntouched) {
  const Outcome outcome = receive(bytes);
  TEST_ASSERT_TRUE(outcome.event == Event::Rejected);
  TEST_ASSERT_EQUAL_STRING(rejectName(reason), rejectName(outcome.reject));
  TEST_ASSERT_FALSE(outcome.redrawn);
  assertCanvas(color);
}

static void test_85_2_wrong_geometry_leaves_the_framebuffer_untouched() {
  receive(config(128));
  assertRejected(Reject::GeometryMismatch, frame(32, 64));  // Same size in bytes.
  assertRejected(Reject::GeometryMismatch, frame(64, 64));
  assertRejected(Reject::GeometryMismatch, frame(1, 1));
}

static void test_85_2_wrong_size_leaves_the_framebuffer_untouched() {
  receive(config(128));
  Bytes truncated = frame();
  truncated.pop_back();
  assertRejected(Reject::WrongSize, truncated);
  Bytes tooLong = frame();
  tooLong.push_back(0);
  assertRejected(Reject::WrongSize, tooLong);
  assertRejected(Reject::WrongSize, {0x03});
}

static void test_85_2_frame_before_config_leaves_the_framebuffer_untouched() {
  TEST_ASSERT_TRUE(receive(frame()).event == Event::Unexpected);
  assertCanvas(kUntouched);

  // The CONFIG of a previous connection does not count.
  receive(config(128));
  session.open();
  TEST_ASSERT_TRUE(receive(frame()).event == Event::Unexpected);
  assertCanvas(kUntouched);
}

static void test_85_2_config_of_another_geometry_is_rejected() {
  assertRejected(Reject::GeometryMismatch, config(128, 64, 64));
  TEST_ASSERT_FALSE(session.configured());
}

static void test_unknown_messages_write_nothing() {
  receive(config(128));
  for (int type = 0; type <= 0xff; type++) {
    if (type == 0x02 || type == 0x03 || type == 0x04 || type == 0x06) continue;
    Bytes bytes = frame();
    bytes[0] = uint8_t(type);
    TEST_ASSERT_TRUE(receive(bytes).event == Event::Unexpected);
  }
  assertCanvas(kUntouched);

  // A WebSocket library may hand over a null pointer for an empty message.
  TEST_ASSERT_TRUE(session.receive(nullptr, 0, canvas).event == Event::Rejected);
}

static void test_85_5_a_frame_is_drawn_with_the_brightness_of_config() {
  const Outcome configured = receive(config(128));
  TEST_ASSERT_TRUE(configured.event == Event::Configured);
  TEST_ASSERT_FALSE(configured.redrawn);

  const Outcome drawn = receive(frame());
  TEST_ASSERT_TRUE(drawn.event == Event::FrameDrawn);
  TEST_ASSERT_TRUE(drawn.redrawn);
  assertCanvas(toRgb565(100, 50, 25));
}

static void test_85_5_a_new_brightness_applies_to_the_displayed_frame() {
  receive(config(128));
  receive(frame());

  TEST_ASSERT_TRUE(receive(config(255)).redrawn);
  assertCanvas(toRgb565(200, 100, 50));
  TEST_ASSERT_FALSE(receive(config(255)).redrawn);
}

static void test_85_6_a_reconnection_does_not_redraw_before_the_first_frame() {
  receive(config(128));
  receive(frame());
  session.open();
  TEST_ASSERT_FALSE(receive(config(255)).redrawn);
  assertCanvas(toRgb565(100, 50, 25));
  TEST_ASSERT_TRUE(receive(frame()).redrawn);
  assertCanvas(toRgb565(200, 100, 50));
}

static void test_40_1_a_delta_of_the_wrong_size_changes_nothing() {
  receive(config(255));
  receive(frame());
  Bytes truncated = delta({{0, 1, 2, 3}, {1, 1, 2, 3}});
  truncated.pop_back();
  assertRejected(Reject::WrongSize, truncated, toRgb565(200, 100, 50));
  Bytes tooLong = delta({{0, 1, 2, 3}});
  tooLong.push_back(0);
  assertRejected(Reject::WrongSize, tooLong, toRgb565(200, 100, 50));
  assertRejected(Reject::WrongSize, {0x04}, toRgb565(200, 100, 50));
}

static void test_40_2_a_delta_out_of_the_panel_changes_nothing() {
  receive(config(128));
  receive(frame());
  // The valid entry comes first: it must not be written either.
  assertRejected(Reject::GeometryMismatch, delta({{0, 255, 255, 255}, {2048, 1, 2, 3}}),
                 toRgb565(100, 50, 25));
  // Nor kept in the image a new brightness is applied to.
  receive(config(255));
  assertCanvas(toRgb565(200, 100, 50));
}

static void test_40_2_a_delta_before_the_first_full_frame_is_not_displayed() {
  TEST_ASSERT_TRUE(receive(delta({{0, 1, 2, 3}})).event == Event::Unexpected);
  receive(config(128));
  TEST_ASSERT_TRUE(receive(delta({{0, 1, 2, 3}})).event == Event::Unexpected);
  assertCanvas(kUntouched);

  // The FULL_FRAME of a previous connection does not count.
  receive(frame());
  session.open();
  receive(config(128));
  TEST_ASSERT_TRUE(receive(delta({{0, 255, 255, 255}})).event == Event::Unexpected);
  assertCanvas(toRgb565(100, 50, 25));
}

static void test_40_3_a_delta_is_drawn_with_the_brightness_of_the_last_config() {
  receive(config(255));
  receive(frame());
  receive(config(128));

  const Outcome drawn = receive(delta({{258, 100, 200, 40}, {2047, 40, 100, 200}}));
  TEST_ASSERT_TRUE(drawn.event == Event::FrameDrawn);
  TEST_ASSERT_TRUE(drawn.redrawn);
  for (size_t i = 0; i < kPanelPixels; i++) {
    const uint16_t expected = i == 258    ? toRgb565(50, 100, 20)
                              : i == 2047 ? toRgb565(20, 50, 100)
                                          : toRgb565(100, 50, 25);
    TEST_ASSERT_EQUAL_HEX16(expected, canvas[i]);
  }
}

static void test_40_3_a_new_brightness_applies_to_the_pixels_of_a_delta() {
  receive(config(128));
  receive(frame());
  receive(delta({{258, 100, 200, 40}}));
  receive(delta({{0, 40, 100, 200}}));

  TEST_ASSERT_TRUE(receive(config(255)).redrawn);
  TEST_ASSERT_EQUAL_HEX16(toRgb565(100, 200, 40), canvas[258]);
  TEST_ASSERT_EQUAL_HEX16(toRgb565(40, 100, 200), canvas[0]);
  TEST_ASSERT_EQUAL_HEX16(toRgb565(200, 100, 50), canvas[1]);
}

static void test_the_last_entry_wins_when_an_index_is_repeated() {
  receive(config(255));
  receive(frame());
  receive(delta({{5, 100, 200, 40}, {5, 40, 100, 200}}));
  TEST_ASSERT_EQUAL_HEX16(toRgb565(40, 100, 200), canvas[5]);
}

static void test_an_empty_delta_is_accepted_without_redrawing() {
  receive(config(255));
  receive(frame());
  const Outcome outcome = receive(delta({}));
  TEST_ASSERT_TRUE(outcome.event == Event::FrameDrawn);
  TEST_ASSERT_FALSE(outcome.redrawn);
  assertCanvas(toRgb565(200, 100, 50));
}

static void test_an_error_is_reported() {
  const Outcome outcome = receive({0x06, 0x04, 2, 0, 'n', 'o'});
  TEST_ASSERT_TRUE(outcome.event == Event::Refused);
  TEST_ASSERT_EQUAL_UINT8(0x04, outcome.error.code);
  TEST_ASSERT_EQUAL(2, outcome.error.textLength);
  assertRejected(Reject::WrongSize, {0x06, 0x04, 3, 0, 'n', 'o'});
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_85_2_wrong_geometry_leaves_the_framebuffer_untouched);
  RUN_TEST(test_85_2_wrong_size_leaves_the_framebuffer_untouched);
  RUN_TEST(test_85_2_frame_before_config_leaves_the_framebuffer_untouched);
  RUN_TEST(test_85_2_config_of_another_geometry_is_rejected);
  RUN_TEST(test_unknown_messages_write_nothing);
  RUN_TEST(test_85_5_a_frame_is_drawn_with_the_brightness_of_config);
  RUN_TEST(test_85_5_a_new_brightness_applies_to_the_displayed_frame);
  RUN_TEST(test_85_6_a_reconnection_does_not_redraw_before_the_first_frame);
  RUN_TEST(test_40_1_a_delta_of_the_wrong_size_changes_nothing);
  RUN_TEST(test_40_2_a_delta_out_of_the_panel_changes_nothing);
  RUN_TEST(test_40_2_a_delta_before_the_first_full_frame_is_not_displayed);
  RUN_TEST(test_40_3_a_delta_is_drawn_with_the_brightness_of_the_last_config);
  RUN_TEST(test_40_3_a_new_brightness_applies_to_the_pixels_of_a_delta);
  RUN_TEST(test_the_last_entry_wins_when_an_index_is_repeated);
  RUN_TEST(test_an_empty_delta_is_accepted_without_redrawing);
  RUN_TEST(test_an_error_is_reported);
  return UNITY_END();
}
