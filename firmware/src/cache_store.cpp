#include "cache_store.h"

#include <Preferences.h>

namespace {
constexpr char kNamespace[] = "bootstrap";
constexpr char kKey[] = "response";
}  // namespace

std::vector<uint8_t> readCache() {
  Preferences preferences;
  // Not read-only, which fails as long as the namespace does not exist.
  if (!preferences.begin(kNamespace, /*readOnly=*/false)) return {};
  if (!preferences.isKey(kKey)) return {};
  std::vector<uint8_t> cache(preferences.getBytesLength(kKey));
  if (cache.empty()) return {};
  cache.resize(preferences.getBytes(kKey, cache.data(), cache.size()));
  return cache;
}

bool writeCache(const std::vector<uint8_t> &cache) {
  Preferences preferences;
  if (!preferences.begin(kNamespace, /*readOnly=*/false)) return false;
  if (cache.empty()) return !preferences.isKey(kKey) || preferences.remove(kKey);
  return preferences.putBytes(kKey, cache.data(), cache.size()) == cache.size();
}
