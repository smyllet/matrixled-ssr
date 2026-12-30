#include <device_core/backoff.h>
#include <device_core/bootstrap.h>
#include <device_core/bootstrap_schedule.h>
#include <unity.h>

#include <string>

using namespace device_core;

static const CacheKey kKey = cacheKey("http://platform", "mxd_prefix_secret", {64, 32});
static constexpr int kUnreachable = -1;

void setUp() {}
void tearDown() {}

static std::string response(const std::string &urls, int width = 64) {
  return R"({"data":{"renderer_urls":)" + urls + R"(,"panel":{"width":)" + std::to_string(width) +
         R"(,"height":32,"chain":1},"scene_version":42}})";
}

struct Device {
  Bootstrap bootstrap{kKey};
  BootstrapSchedule schedule;

  BootstrapAction ask(int status, const std::string &body = "") {
    const BootstrapAction action = bootstrap.handle(status, body.data(), body.size());
    schedule.asked(action);
    return action;
  }

  void fail(int times) {
    for (int i = 0; i < times; i++) schedule.attemptFailed();
  }
};

// A device that knows its renderer, ws://old.
static Device started() {
  Device device;
  device.ask(200, response(R"(["ws://old"])"));
  return device;
}

static void expectReason(AskReason expected, const Device &device) {
  TEST_ASSERT_EQUAL_UINT8(static_cast<uint8_t>(expected),
                          static_cast<uint8_t>(device.schedule.reason()));
}

static void expectAction(BootstrapAction expected, BootstrapAction actual) {
  TEST_ASSERT_EQUAL_UINT8(static_cast<uint8_t>(expected), static_cast<uint8_t>(actual));
}

static void expectHost(const char *host, const Device &device) {
  TEST_ASSERT_EQUAL_size_t(1, device.bootstrap.addresses().size());
  TEST_ASSERT_EQUAL_STRING(host, device.bootstrap.addresses()[0].host.c_str());
}

static void test_100_1_a_connected_device_that_moves_asks_for_its_new_renderer() {
  Device device = started();
  device.schedule.configReceived();
  expectReason(AskReason::None, device);

  device.schedule.errorReceived(0x09);
  expectReason(AskReason::Refused, device);
  expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://new"])")));
  expectHost("new", device);
  expectReason(AskReason::None, device);
}

static void test_100_2_a_device_moved_while_offline_asks_for_its_new_renderer() {
  Device device = started();
  device.schedule.errorReceived(0x04);
  device.schedule.attemptFailed();
  expectReason(AskReason::Refused, device);
  expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://new"])")));
  expectHost("new", device);
  expectReason(AskReason::None, device);
}

static void test_100_2_the_same_renderer_can_refuse_again() {
  Device device = started();
  for (int i = 0; i < 20; i++) {
    device.schedule.errorReceived(0x04);
    device.schedule.attemptFailed();
    expectReason(AskReason::Refused, device);
    expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://old"])")));
    expectHost("old", device);
  }
}

static void test_100_2_the_other_errors_do_not_ask() {
  for (const uint8_t code : {0x01, 0x02, 0x03, 0x05, 0x06, 0x07, 0x08, 0x0a, 0xff}) {
    Device device = started();
    device.schedule.errorReceived(code);
    expectReason(AskReason::None, device);
  }
}

static void test_100_3_only_the_platform_stops_a_device_whose_token_is_revoked() {
  for (const uint8_t code : {0x04, 0x09}) {
    Device device = started();
    device.schedule.errorReceived(code);
    expectReason(AskReason::Refused, device);
    expectAction(BootstrapAction::TokenRefused, device.ask(401));
    TEST_ASSERT_TRUE(device.bootstrap.cacheChanged());
    TEST_ASSERT_TRUE(device.bootstrap.cache().empty());
    TEST_ASSERT_TRUE(device.bootstrap.addresses().empty());
  }
}

static void test_100_4_a_renderer_is_looked_for_after_5_failures() {
  Device device = started();
  device.fail(4);
  expectReason(AskReason::None, device);
  device.fail(1);
  expectReason(AskReason::Failures, device);

  expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://new"])")));
  expectHost("new", device);
  expectReason(AskReason::None, device);
}

static void test_100_4_then_every_5_failures_keeping_the_address() {
  Device device = started();
  for (int i = 0; i < 100; i++) {
    device.fail(4);
    expectReason(AskReason::None, device);
    device.fail(1);
    expectReason(AskReason::Failures, device);
    expectAction(BootstrapAction::UseCache, device.ask(kUnreachable));
    expectHost("old", device);
    expectReason(AskReason::None, device);
  }
}

static void test_100_4_a_config_clears_the_failures() {
  Device device = started();
  device.fail(4);
  device.schedule.configReceived();
  device.fail(4);
  expectReason(AskReason::None, device);
  device.fail(1);
  expectReason(AskReason::Failures, device);
}

static void test_100_4_without_a_usable_answer_the_old_address_is_dropped() {
  for (const std::string &body : {response("[]"), response(R"(["ws://new"])", 128)}) {
    Device device = started();
    device.fail(5);
    device.ask(200, body);
    TEST_ASSERT_TRUE(device.bootstrap.addresses().empty());
    expectReason(AskReason::NoAddress, device);

    expectAction(BootstrapAction::Unavailable, device.ask(kUnreachable));
    expectReason(AskReason::NoAddress, device);
    expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://new"])")));
    expectReason(AskReason::None, device);
  }
}

static void test_100_5_a_refused_device_keeps_asking_while_the_platform_is_unreachable() {
  Device device = started();
  Backoff backoff;
  uint32_t previousDelay = 0;
  device.schedule.errorReceived(0x09);
  for (int i = 0; i < 20; i++) {
    const uint32_t delay = backoff.nextDelayMs(0);
    TEST_ASSERT_TRUE(delay > previousDelay || delay == 24000);
    previousDelay = delay;

    expectReason(AskReason::Refused, device);
    expectAction(BootstrapAction::UseCache, device.ask(kUnreachable));
    expectHost("old", device);
    // Whether the renderer refuses again or is unreachable too.
    if (i % 2 == 0) device.schedule.errorReceived(0x04);
    device.schedule.attemptFailed();
  }

  expectAction(BootstrapAction::UseResponse, device.ask(200, response(R"(["ws://new"])")));
  expectReason(AskReason::None, device);
}

static void test_100_5_a_config_lifts_the_refusal() {
  Device device = started();
  device.schedule.errorReceived(0x04);
  device.ask(kUnreachable);
  device.schedule.configReceived();
  expectReason(AskReason::None, device);
}

static void test_100_5_a_device_without_an_address_always_asks() {
  Device device;
  expectReason(AskReason::NoAddress, device);
  expectAction(BootstrapAction::Unavailable, device.ask(kUnreachable));
  expectReason(AskReason::NoAddress, device);
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_100_1_a_connected_device_that_moves_asks_for_its_new_renderer);
  RUN_TEST(test_100_2_a_device_moved_while_offline_asks_for_its_new_renderer);
  RUN_TEST(test_100_2_the_same_renderer_can_refuse_again);
  RUN_TEST(test_100_2_the_other_errors_do_not_ask);
  RUN_TEST(test_100_3_only_the_platform_stops_a_device_whose_token_is_revoked);
  RUN_TEST(test_100_4_a_renderer_is_looked_for_after_5_failures);
  RUN_TEST(test_100_4_then_every_5_failures_keeping_the_address);
  RUN_TEST(test_100_4_a_config_clears_the_failures);
  RUN_TEST(test_100_4_without_a_usable_answer_the_old_address_is_dropped);
  RUN_TEST(test_100_5_a_refused_device_keeps_asking_while_the_platform_is_unreachable);
  RUN_TEST(test_100_5_a_config_lifts_the_refusal);
  RUN_TEST(test_100_5_a_device_without_an_address_always_asks);
  return UNITY_END();
}
