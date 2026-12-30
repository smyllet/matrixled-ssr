#include <device_core/cache.h>
#include <unity.h>

#include <algorithm>
#include <string>
#include <vector>

using namespace device_core;

static const PanelSize kPanel = {64, 32};
static const CacheKey kKey = cacheKey("http://platform", "mxd_prefix_secret", kPanel);
static const std::vector<std::string> kUrls = {"wss://a:8889", "", "ws://b"};

void setUp() {}
void tearDown() {}

static bool decodes(const std::vector<uint8_t> &cache, const CacheKey &key = kKey) {
  std::vector<std::string> urls = {"untouched"};
  const bool decoded = decodeCache(cache.data(), cache.size(), key, urls);
  if (!decoded) TEST_ASSERT_TRUE(urls == std::vector<std::string>{"untouched"});
  return decoded;
}

// Only the checksum is right, to reach the checks behind it.
static std::vector<uint8_t> withChecksum(std::vector<uint8_t> content) {
  uint64_t hash = 0xcbf29ce484222325;
  for (const uint8_t byte : content) hash = (hash ^ byte) * 0x100000001b3;
  for (int i = 0; i < 8; i++) content.push_back(static_cast<uint8_t>(hash >> (8 * i)));
  return content;
}

static std::vector<uint8_t> content() {
  std::vector<uint8_t> cache = encodeCache(kKey, kUrls);
  cache.resize(cache.size() - 8);
  return cache;
}

static void test_5_3_reads_back_what_it_wrote() {
  const std::vector<uint8_t> cache = encodeCache(kKey, kUrls);
  std::vector<std::string> urls;
  TEST_ASSERT_TRUE(decodeCache(cache.data(), cache.size(), kKey, urls));
  TEST_ASSERT_TRUE(urls == kUrls);
  TEST_ASSERT_TRUE(decodes(withChecksum(content())));
}

static void test_5_3_ignores_the_cache_of_another_token_platform_or_panel() {
  const std::vector<uint8_t> cache = encodeCache(kKey, kUrls);
  TEST_ASSERT_FALSE(decodes(cache, cacheKey("http://platform", "mxd_prefix_other", kPanel)));
  TEST_ASSERT_FALSE(decodes(cache, cacheKey("http://other", "mxd_prefix_secret", kPanel)));
  TEST_ASSERT_FALSE(decodes(cache, cacheKey("http://platform", "mxd_prefix_secret", {64, 64})));
  TEST_ASSERT_FALSE(decodes(cache, cacheKey("http://platformmxd", "_prefix_secret", kPanel)));
}

static void test_5_3_the_token_is_not_in_the_cache() {
  const std::vector<uint8_t> cache = encodeCache(kKey, kUrls);
  for (const std::string part : {"mxd_", "prefix", "secret"}) {
    TEST_ASSERT_TRUE(std::search(cache.begin(), cache.end(), part.begin(), part.end()) ==
                     cache.end());
  }
}

static void test_5_3_ignores_a_corrupt_cache() {
  const std::vector<uint8_t> cache = encodeCache(kKey, kUrls);
  for (size_t i = 0; i < cache.size(); i++) {
    std::vector<uint8_t> changed = cache;
    changed[i] ^= 0x01;
    TEST_ASSERT_FALSE(decodes(changed));
    TEST_ASSERT_FALSE(decodes({cache.begin(), cache.begin() + static_cast<long>(i)}));
  }
  TEST_ASSERT_FALSE(decodes({}));
}

static void test_5_3_ignores_a_cache_of_another_format() {
  std::vector<uint8_t> otherFormat = content();
  otherFormat[2] = 2;
  TEST_ASSERT_FALSE(decodes(withChecksum(otherFormat)));

  for (const uint8_t count : {0, 2, 4, 5, 255}) {
    std::vector<uint8_t> otherCount = content();
    otherCount[15] = count;
    TEST_ASSERT_FALSE(decodes(withChecksum(otherCount)));
  }

  std::vector<uint8_t> tooLong = content();
  tooLong[16] = 0xff;
  tooLong[17] = 0xff;
  TEST_ASSERT_FALSE(decodes(withChecksum(tooLong)));
}

static void test_5_3_writes_nothing_it_could_not_read_back() {
  TEST_ASSERT_TRUE(encodeCache(kKey, {}).empty());
  TEST_ASSERT_TRUE(encodeCache(kKey, {"a", "b", "c", "d", "e"}).empty());
  TEST_ASSERT_TRUE(encodeCache(kKey, {std::string(65536, 'a')}).empty());
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_5_3_reads_back_what_it_wrote);
  RUN_TEST(test_5_3_ignores_the_cache_of_another_token_platform_or_panel);
  RUN_TEST(test_5_3_the_token_is_not_in_the_cache);
  RUN_TEST(test_5_3_ignores_a_corrupt_cache);
  RUN_TEST(test_5_3_ignores_a_cache_of_another_format);
  RUN_TEST(test_5_3_writes_nothing_it_could_not_read_back);
  return UNITY_END();
}
