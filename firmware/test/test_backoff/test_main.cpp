#include <device_core/backoff.h>
#include <unity.h>

#include <initializer_list>

using device_core::Backoff;

void setUp() {}
void tearDown() {}

static void test_85_6_delays_double_from_1_s_up_to_30_s() {
  Backoff shortest;
  for (uint32_t expected : {1000, 2000, 4000, 8000, 16000, 24000, 24000}) {
    TEST_ASSERT_EQUAL_UINT32(expected, shortest.nextDelayMs(0));
  }

  // The longest random part is a quarter of the base.
  Backoff longest;
  for (uint32_t base : {1000, 2000, 4000, 8000, 16000, 24000, 24000}) {
    TEST_ASSERT_EQUAL_UINT32(base + base / 4, longest.nextDelayMs(base / 4));
  }
}

static void test_85_6_delays_stay_between_1_s_and_30_s() {
  Backoff backoff;
  uint32_t random = 1;
  for (int i = 0; i < 10000; i++) {
    random = random * 1664525 + 1013904223;
    const uint32_t delay = backoff.nextDelayMs(random);
    TEST_ASSERT_GREATER_OR_EQUAL_UINT32(1000, delay);
    TEST_ASSERT_LESS_OR_EQUAL_UINT32(30000, delay);
  }
  TEST_ASSERT_LESS_OR_EQUAL_UINT32(30000, backoff.nextDelayMs(UINT32_MAX));
}

static void test_85_6_the_longest_delay_is_still_random() {
  Backoff backoff;
  for (int i = 0; i < 10; i++) backoff.nextDelayMs(0);
  TEST_ASSERT_NOT_EQUAL_UINT32(backoff.nextDelayMs(1), backoff.nextDelayMs(2));
}

static void test_85_6_a_stable_session_starts_again_from_1_s() {
  Backoff backoff;
  for (int i = 0; i < 10; i++) backoff.nextDelayMs(0);
  backoff.reset();
  TEST_ASSERT_EQUAL_UINT32(1000, backoff.nextDelayMs(0));
}

static void test_85_6_only_a_refused_token_ends_the_attempts() {
  for (uint8_t code = 0x01; code <= 0x0a; code++) {
    const bool tokenRefused = code == 0x04 || code == 0x09;
    TEST_ASSERT_EQUAL(!tokenRefused, device_core::shouldRetryAfter(code));
  }
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_85_6_delays_double_from_1_s_up_to_30_s);
  RUN_TEST(test_85_6_delays_stay_between_1_s_and_30_s);
  RUN_TEST(test_85_6_the_longest_delay_is_still_random);
  RUN_TEST(test_85_6_a_stable_session_starts_again_from_1_s);
  RUN_TEST(test_85_6_only_a_refused_token_ends_the_attempts);
  return UNITY_END();
}
