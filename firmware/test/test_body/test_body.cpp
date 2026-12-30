#include <device_core/body.h>
#include <unity.h>

#include <string>

using namespace device_core;

static const BodyLimits kLimits = {16, 5000, 10000};

void setUp() {}
void tearDown() {}

static BodyState receive(BodyReader &reader, const std::string &data, uint32_t nowMs,
                         bool connected = true) {
  return reader.update(reinterpret_cast<const uint8_t *>(data.data()), data.size(), connected,
                       nowMs);
}

static BodyState wait(BodyReader &reader, uint32_t nowMs) { return receive(reader, "", nowMs); }

static void expectState(BodyState expected, BodyState actual) {
  TEST_ASSERT_EQUAL_UINT8(static_cast<uint8_t>(expected), static_cast<uint8_t>(actual));
}

static void test_5_2_reads_a_body_of_the_announced_size() {
  BodyReader reader(6, kLimits, 0);
  expectState(BodyState::Reading, receive(reader, "abc", 10));
  expectState(BodyState::Complete, receive(reader, "def", 20));
  TEST_ASSERT_EQUAL_STRING("abcdef", reader.body().c_str());
}

static void test_5_2_without_a_size_the_body_ends_with_the_connection() {
  BodyReader reader(-1, kLimits, 0);
  expectState(BodyState::Reading, receive(reader, "abc", 10));
  expectState(BodyState::Complete, receive(reader, "", 20, false));
  TEST_ASSERT_EQUAL_STRING("abc", reader.body().c_str());
}

static void test_5_2_an_empty_body_is_complete_at_once() {
  expectState(BodyState::Complete, BodyReader(0, kLimits, 0).state());
}

static void test_5_3_a_cut_body_fails() {
  BodyReader reader(6, kLimits, 0);
  expectState(BodyState::Failed, receive(reader, "abc", 10, false));
}

static void test_5_3_a_silent_server_fails_with_or_without_a_size() {
  for (const int size : {6, -1}) {
    BodyReader reader(size, kLimits, 0);
    receive(reader, "abc", 1000);
    expectState(BodyState::Reading, wait(reader, 5999));
    expectState(BodyState::Failed, wait(reader, 6000));
  }
}

static void test_5_3_a_server_that_trickles_fails() {
  BodyReader reader(16, kLimits, 0);
  for (uint32_t now = 1000; now < 10000; now += 1000) {
    expectState(BodyState::Reading, receive(reader, "a", now));
  }
  expectState(BodyState::Failed, receive(reader, "a", 10000));
}

static void test_5_3_a_body_too_large_fails() {
  expectState(BodyState::Failed, BodyReader(17, kLimits, 0).state());

  BodyReader reader(-1, kLimits, 0);
  expectState(BodyState::Reading, receive(reader, std::string(16, 'a'), 10));
  expectState(BodyState::Failed, receive(reader, "a", 20));
}

static void test_5_3_the_clock_may_wrap_around() {
  BodyReader reader(6, kLimits, UINT32_MAX - 1000);
  expectState(BodyState::Reading, wait(reader, 3000));
  expectState(BodyState::Failed, wait(reader, 4000));
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_5_2_reads_a_body_of_the_announced_size);
  RUN_TEST(test_5_2_without_a_size_the_body_ends_with_the_connection);
  RUN_TEST(test_5_2_an_empty_body_is_complete_at_once);
  RUN_TEST(test_5_3_a_cut_body_fails);
  RUN_TEST(test_5_3_a_silent_server_fails_with_or_without_a_size);
  RUN_TEST(test_5_3_a_server_that_trickles_fails);
  RUN_TEST(test_5_3_a_body_too_large_fails);
  RUN_TEST(test_5_3_the_clock_may_wrap_around);
  return UNITY_END();
}
