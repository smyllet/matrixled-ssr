#include <device_core/url.h>
#include <unity.h>

#include <string>

using namespace device_core;

void setUp() {}
void tearDown() {}

static void expectUrl(const char *text, Scheme scheme, const char *host, uint16_t port,
                      const char *target) {
  Url url;
  TEST_ASSERT_TRUE_MESSAGE(parseUrl(text, url), text);
  TEST_ASSERT_TRUE_MESSAGE(url.scheme == scheme, text);
  TEST_ASSERT_EQUAL_STRING_MESSAGE(host, url.host.c_str(), text);
  TEST_ASSERT_EQUAL_UINT16_MESSAGE(port, url.port, text);
  TEST_ASSERT_EQUAL_STRING_MESSAGE(target, url.target.c_str(), text);
}

static void test_5_1_splits_an_address() {
  expectUrl("ws://192.168.1.50:8889", Scheme::Ws, "192.168.1.50", 8889, "/");
  expectUrl("wss://renderer.example.net:8889/device?a=b", Scheme::Wss, "renderer.example.net", 8889,
            "/device?a=b");
  expectUrl("ws://my_host-1:65535/", Scheme::Ws, "my_host-1", 65535, "/");
  expectUrl("WSS://Example.net", Scheme::Wss, "Example.net", 443, "/");
  expectUrl("ws://host?a=b", Scheme::Ws, "host", 80, "/?a=b");
  expectUrl("ws://host:/a:b", Scheme::Ws, "host", 80, "/a:b");
}

static void test_5_1_refuses_an_address_it_cannot_use() {
  for (const char *text :
       {"", "ws", "ws:", "ws:/host", "ws://", "ws://:8889", "ws:///path", "ftp://host",
        "//host", "ws://host:0", "ws://host:65536", "ws://host:99999999999", "ws://host:80a",
        "ws://host:-1", "ws://user:secret@host", "ws://user@host", "ws://[fe80::1]:8889",
        "ws://host/#part", "ws://ho st", "ws://host/a b", "ws://host\r\n", " ws://host",
        "ws://h\xc3\xb4te", "ws://host\\path"}) {
    Url url;
    TEST_ASSERT_FALSE_MESSAGE(parseUrl(text, url), text);
  }
}

static void test_5_1_refuses_an_address_over_255_characters() {
  std::string text = "ws://host/";
  text.resize(kMaxUrlLength, 'a');
  Url url;
  TEST_ASSERT_TRUE(parseUrl(text, url));
  text += 'a';
  TEST_ASSERT_FALSE(parseUrl(text, url));
}

static void expectBootstrap(const char *platform, Scheme scheme, const char *host, uint16_t port) {
  Url url;
  TEST_ASSERT_TRUE_MESSAGE(bootstrapUrl(platform, url), platform);
  TEST_ASSERT_TRUE_MESSAGE(url.scheme == scheme, platform);
  TEST_ASSERT_EQUAL_STRING_MESSAGE(host, url.host.c_str(), platform);
  TEST_ASSERT_EQUAL_UINT16_MESSAGE(port, url.port, platform);
  TEST_ASSERT_EQUAL_STRING_MESSAGE("/api/v1/device/bootstrap", url.target.c_str(), platform);
}

static void test_5_4_the_platform_address_gives_the_bootstrap() {
  expectBootstrap("http://192.168.1.10:3000", Scheme::Http, "192.168.1.10", 3000);
  expectBootstrap("http://192.168.1.10:3000/", Scheme::Http, "192.168.1.10", 3000);
  expectBootstrap("http://platform.local", Scheme::Http, "platform.local", 80);
  expectBootstrap("https://platform.example.net", Scheme::Https, "platform.example.net", 443);
}

static void test_5_4_an_invalid_platform_address_is_refused() {
  for (const char *platform : {"", "192.168.1.10:3000", "ws://192.168.1.10:3000",
                               "http://192.168.1.10:3000/api", "http://host/?a=b", "http://",
                               "http://host:port"}) {
    Url url;
    TEST_ASSERT_FALSE_MESSAGE(bootstrapUrl(platform, url), platform);
  }
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_5_1_splits_an_address);
  RUN_TEST(test_5_1_refuses_an_address_it_cannot_use);
  RUN_TEST(test_5_1_refuses_an_address_over_255_characters);
  RUN_TEST(test_5_4_the_platform_address_gives_the_bootstrap);
  RUN_TEST(test_5_4_an_invalid_platform_address_is_refused);
  return UNITY_END();
}
