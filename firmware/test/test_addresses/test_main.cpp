#include <device_core/addresses.h>
#include <unity.h>

#include <initializer_list>
#include <string>
#include <vector>

using namespace device_core;

void setUp() {}
void tearDown() {}

static void expectHosts(const std::vector<std::string> &urls, Scheme scheme,
                        std::initializer_list<const char *> hosts) {
  const std::vector<Url> selected = selectAddresses(urls);
  TEST_ASSERT_EQUAL_size_t(hosts.size(), selected.size());
  size_t i = 0;
  for (const char *host : hosts) {
    TEST_ASSERT_TRUE(selected[i].scheme == scheme);
    TEST_ASSERT_EQUAL_STRING(host, selected[i].host.c_str());
    i++;
  }
}

static void test_5_1_keeps_only_wss_when_there_is_one() {
  expectHosts({"ws://a", "wss://b", "ws://c", "wss://d"}, Scheme::Wss, {"b", "d"});
  expectHosts({"ws://a", "WSS://b"}, Scheme::Wss, {"b"});
}

static void test_5_1_keeps_ws_in_order_when_there_is_no_wss() {
  expectHosts({"ws://a", "ws://b"}, Scheme::Ws, {"a", "b"});
}

static void test_5_1_an_unusable_wss_does_not_bring_back_ws() {
  expectHosts({"ws://a", "wss://[fe80::1]:8889"}, Scheme::Wss, {});
  expectHosts({"ws://a", "wss://[fe80::1]", "wss://b"}, Scheme::Wss, {"b"});
}

static void test_5_1_skips_what_it_cannot_use() {
  expectHosts({}, Scheme::Ws, {});
  expectHosts({"http://a", "mqtt://b", "", "ws://c"}, Scheme::Ws, {"c"});
  expectHosts({"ws://[fe80::1]", "ws://b"}, Scheme::Ws, {"b"});
}

static void test_5_1_tries_each_address_once_before_waiting() {
  AddressList list;
  TEST_ASSERT_TRUE(list.empty());

  list.set(selectAddresses({"ws://a", "ws://b", "ws://c"}));
  TEST_ASSERT_FALSE(list.empty());
  for (int round = 0; round < 2; round++) {
    TEST_ASSERT_EQUAL_STRING("a", list.current().host.c_str());
    TEST_ASSERT_TRUE(list.next());
    TEST_ASSERT_EQUAL_STRING("b", list.current().host.c_str());
    TEST_ASSERT_TRUE(list.next());
    TEST_ASSERT_EQUAL_STRING("c", list.current().host.c_str());
    TEST_ASSERT_FALSE(list.next());
    list.restart();
  }
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_5_1_keeps_only_wss_when_there_is_one);
  RUN_TEST(test_5_1_keeps_ws_in_order_when_there_is_no_wss);
  RUN_TEST(test_5_1_an_unusable_wss_does_not_bring_back_ws);
  RUN_TEST(test_5_1_skips_what_it_cannot_use);
  RUN_TEST(test_5_1_tries_each_address_once_before_waiting);
  return UNITY_END();
}
