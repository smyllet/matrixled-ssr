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

static Outcome receive(const Bytes &bytes) {
  return session.receive(bytes.data(), bytes.size(), canvas);
}

static void assertCanvas(uint16_t color) {
  TEST_ASSERT_EACH_EQUAL_HEX16(color, canvas, kPanelPixels);
}

static void assertRejected(Reject reason, const Bytes &bytes) {
  const Outcome outcome = receive(bytes);
  TEST_ASSERT_TRUE(outcome.event == Event::Rejected);
  TEST_ASSERT_EQUAL_STRING(rejectName(reason), rejectName(outcome.reject));
  TEST_ASSERT_FALSE(outcome.redrawn);
  assertCanvas(kUntouched);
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
    if (type == 0x02 || type == 0x03 || type == 0x06) continue;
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
  RUN_TEST(test_an_error_is_reported);
  return UNITY_END();
}
