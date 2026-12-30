#include <device_core/bootstrap.h>
#include <unity.h>

#include <string>
#include <vector>

using namespace device_core;

static const CacheKey kKey = cacheKey("http://platform", "mxd_prefix_secret", {64, 32});

void setUp() {}
void tearDown() {}

static std::string response(const std::string &urls, const std::string &panel =
                                                         R"({"width":64,"height":32,"chain":1})") {
  return R"({"data":{"renderer_urls":)" + urls + R"(,"panel":)" + panel +
         R"(,"scene_version":42}})";
}

static BootstrapAction handle(Bootstrap &bootstrap, int status, const std::string &body = "") {
  return bootstrap.handle(status, body.data(), body.size());
}

static bool parses(const std::string &body) {
  BootstrapResponse out;
  return parseBootstrapResponse(body.data(), body.size(), out);
}

// A device restarted with the cache of an earlier start.
static Bootstrap restarted(const std::string &url = "ws://cached") {
  Bootstrap bootstrap(kKey);
  bootstrap.load(encodeCache(kKey, {url}));
  return bootstrap;
}

static void expectAction(BootstrapAction expected, BootstrapAction actual) {
  TEST_ASSERT_EQUAL_UINT8(static_cast<uint8_t>(expected), static_cast<uint8_t>(actual));
}

static void expectSingleHost(const char *host, const Bootstrap &bootstrap) {
  TEST_ASSERT_EQUAL_size_t(1, bootstrap.addresses().size());
  TEST_ASSERT_EQUAL_STRING(host, bootstrap.addresses()[0].host.c_str());
}

static void test_5_2_reads_the_documented_response() {
  const std::string body = R"({
    "data": {
      "renderer_urls": ["wss://renderer.example.net:8889", "ws:\/\/192.168.1.50:8889"],
      "panel": { "width": 64, "height": 32, "chain": 1 },
      "scene_version": 42
    }
  })";
  BootstrapResponse out;
  TEST_ASSERT_TRUE(parseBootstrapResponse(body.data(), body.size(), out));
  TEST_ASSERT_EQUAL_size_t(2, out.rendererUrls.size());
  TEST_ASSERT_EQUAL_STRING("wss://renderer.example.net:8889", out.rendererUrls[0].c_str());
  TEST_ASSERT_EQUAL_STRING("ws://192.168.1.50:8889", out.rendererUrls[1].c_str());
  TEST_ASSERT_EQUAL_UINT16(64, out.panel.width);
  TEST_ASSERT_EQUAL_UINT16(32, out.panel.height);
}

static void test_5_2_accepts_a_null_scene_version_and_unknown_fields() {
  TEST_ASSERT_TRUE(parses(R"({"data":{"renderer_urls":[],"panel":{"width":64,"height":32,
      "chain":1},"scene_version":null,"later":[1]},"meta":{}})"));
}

static void test_5_2_refuses_a_malformed_response() {
  const std::string panel = R"("panel":{"width":64,"height":32,"chain":1})";
  for (const std::string &body : std::vector<std::string>{
           "", "null", "[]", "not json", "<html></html>", "{}", R"({"data":null})",
           R"({"data":[]})", R"({"renderer_urls":[],)" + panel + "}",
           R"({"data":{)" + panel + "}}", R"({"data":{"renderer_urls":[]}})",
           response("null"), response(R"("ws://a")"), response("{}"), response("[1]"),
           response("[null]"), response(R"([["ws://a"]])"), response("[]", "null"),
           response("[]", R"({"width":64})"), response("[]", R"({"width":"64","height":32})"),
           response("[]", R"({"width":-64,"height":32})"),
           response("[]", R"({"width":65600,"height":32})"),
           response(R"(["ws://a","ws://b","ws://c","ws://d","ws://e"])")}) {
    TEST_ASSERT_FALSE_MESSAGE(parses(body), body.c_str());
  }

  // Cut anywhere, as by a connection lost midway.
  const std::string whole = response(R"(["ws://a"])");
  for (size_t size = 0; size < whole.size(); size++) {
    TEST_ASSERT_FALSE(parses(whole.substr(0, size)));
  }
}

static void test_5_2_a_reassigned_device_takes_its_new_renderer() {
  Bootstrap bootstrap = restarted("ws://old");
  expectAction(BootstrapAction::UseResponse,
               handle(bootstrap, 200, response(R"(["ws://new"])")));
  expectSingleHost("new", bootstrap);
  TEST_ASSERT_TRUE(bootstrap.cacheChanged());

  Bootstrap next(kKey);
  next.load(bootstrap.cache());
  expectAction(BootstrapAction::UseCache, handle(next, -1));
  expectSingleHost("new", next);
}

static void test_5_2_the_same_answer_is_not_written_again() {
  Bootstrap bootstrap(kKey);
  const std::string body = response(R"(["ws://a","wss://b"])");
  handle(bootstrap, 200, body);
  TEST_ASSERT_TRUE(bootstrap.cacheChanged());

  Bootstrap next(kKey);
  next.load(bootstrap.cache());
  expectAction(BootstrapAction::UseResponse, handle(next, 200, body));
  TEST_ASSERT_FALSE(next.cacheChanged());
}

static void test_5_1_the_choice_applies_to_the_response_and_to_the_cache() {
  Bootstrap bootstrap(kKey);
  handle(bootstrap, 200, response(R"(["ws://a","wss://b"])"));
  expectSingleHost("b", bootstrap);
  expectAction(BootstrapAction::UseCache, handle(bootstrap, -1));
  expectSingleHost("b", bootstrap);
}

static void test_5_3_any_failure_falls_back_on_the_cache() {
  const std::string valid = response(R"(["ws://new"])");
  for (const int status : {-11, -1, 0, 201, 204, 301, 302, 307, 400, 403, 404, 429, 500, 503}) {
    Bootstrap bootstrap = restarted();
    expectAction(BootstrapAction::UseCache, handle(bootstrap, status, valid));
    expectSingleHost("cached", bootstrap);
    TEST_ASSERT_FALSE(bootstrap.cacheChanged());
  }
  for (const std::string &body :
       {std::string("<html></html>"), valid + std::string(kMaxBootstrapBodySize, ' ')}) {
    Bootstrap bootstrap = restarted();
    expectAction(BootstrapAction::UseCache, handle(bootstrap, 200, body));
    expectSingleHost("cached", bootstrap);
    TEST_ASSERT_FALSE(bootstrap.cacheChanged());
  }
}

static void test_5_3_without_a_usable_cache_it_asks_again() {
  Bootstrap bootstrap(kKey);
  expectAction(BootstrapAction::Unavailable, handle(bootstrap, -1));
  expectAction(BootstrapAction::Unavailable, handle(bootstrap, 503));
  expectAction(BootstrapAction::UseResponse,
               handle(bootstrap, 200, response(R"(["ws://a"])")));

  Bootstrap corrupt(kKey);
  corrupt.load({'M', 'B', 1, 2, 3});
  expectAction(BootstrapAction::Unavailable, handle(corrupt, -1));

  Bootstrap otherToken(cacheKey("http://platform", "mxd_other_secret", {64, 32}));
  otherToken.load(encodeCache(kKey, {"ws://cached"}));
  expectAction(BootstrapAction::Unavailable, handle(otherToken, -1));
}

static void test_5_3_a_refused_token_erases_the_cache() {
  Bootstrap bootstrap = restarted();
  expectAction(BootstrapAction::TokenRefused, handle(bootstrap, 401, response(R"(["ws://a"])")));
  TEST_ASSERT_TRUE(bootstrap.cacheChanged());
  TEST_ASSERT_TRUE(bootstrap.cache().empty());
  TEST_ASSERT_TRUE(bootstrap.addresses().empty());
}

static void test_5_3_an_empty_list_keeps_the_cache_without_using_it() {
  for (const char *urls : {"[]", R"(["mqtt://a"])", R"(["ws://a","wss://[fe80::1]"])"}) {
    Bootstrap bootstrap = restarted();
    const std::vector<uint8_t> before = bootstrap.cache();
    expectAction(BootstrapAction::NoAddress, handle(bootstrap, 200, response(urls)));
    TEST_ASSERT_TRUE(bootstrap.addresses().empty());
    TEST_ASSERT_FALSE(bootstrap.cacheChanged());
    TEST_ASSERT_TRUE(bootstrap.cache() == before);

    // The platform has spoken: an outage does not bring the old address back.
    expectAction(BootstrapAction::Unavailable, handle(bootstrap, -1));
    // The next start can use it.
    Bootstrap next(kKey);
    next.load(bootstrap.cache());
    expectAction(BootstrapAction::UseCache, handle(next, -1));
  }
}

static void test_5_2_another_panel_is_neither_used_nor_cached() {
  Bootstrap bootstrap = restarted();
  expectAction(BootstrapAction::PanelMismatch,
               handle(bootstrap, 200,
                      response(R"(["ws://a"])", R"({"width":128,"height":64,"chain":1})")));
  TEST_ASSERT_EQUAL_UINT16(128, bootstrap.declaredPanel().width);
  TEST_ASSERT_EQUAL_UINT16(64, bootstrap.declaredPanel().height);
  TEST_ASSERT_TRUE(bootstrap.addresses().empty());
  TEST_ASSERT_FALSE(bootstrap.cacheChanged());
  expectAction(BootstrapAction::Unavailable, handle(bootstrap, -1));

  // Once the device is corrected in the dashboard, it connects.
  expectAction(BootstrapAction::UseResponse,
               handle(bootstrap, 200, response(R"(["ws://a"])")));
}

static void test_5_2_the_number_of_chained_panels_is_not_compared() {
  Bootstrap bootstrap(kKey);
  expectAction(BootstrapAction::UseResponse,
               handle(bootstrap, 200,
                      response(R"(["ws://a"])", R"({"width":64,"height":32,"chain":2})")));
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_5_1_the_choice_applies_to_the_response_and_to_the_cache);
  RUN_TEST(test_5_2_reads_the_documented_response);
  RUN_TEST(test_5_2_accepts_a_null_scene_version_and_unknown_fields);
  RUN_TEST(test_5_2_refuses_a_malformed_response);
  RUN_TEST(test_5_2_a_reassigned_device_takes_its_new_renderer);
  RUN_TEST(test_5_2_the_same_answer_is_not_written_again);
  RUN_TEST(test_5_2_another_panel_is_neither_used_nor_cached);
  RUN_TEST(test_5_2_the_number_of_chained_panels_is_not_compared);
  RUN_TEST(test_5_3_any_failure_falls_back_on_the_cache);
  RUN_TEST(test_5_3_without_a_usable_cache_it_asks_again);
  RUN_TEST(test_5_3_a_refused_token_erases_the_cache);
  RUN_TEST(test_5_3_an_empty_list_keeps_the_cache_without_using_it);
  return UNITY_END();
}
