// The last bootstrap response worth keeping, as written in flash.
#pragma once

#include <cstddef>
#include <cstdint>
#include <string>
#include <string_view>
#include <vector>

namespace device_core {

// Addresses a renderer can declare, a bound set by the platform.
constexpr size_t kMaxAddresses = 4;

// Total size in pixels, as in CONFIG.
struct PanelSize {
  uint16_t width = 0;
  uint16_t height = 0;

  bool operator==(const PanelSize &other) const {
    return width == other.width && height == other.height;
  }
};

// What a response depends on. A cache written for anything else is ignored, for example
// after a flash with another token.
struct CacheKey {
  uint64_t fingerprint = 0;
  PanelSize panel;
};

// The flash already holds the token, in the firmware. The fingerprint only avoids a second
// copy, which would outlive a new token: it is not a cryptographic hash.
CacheKey cacheKey(std::string_view platformUrl, std::string_view token, PanelSize panel);

// Returns nothing for a list that decodeCache would refuse.
std::vector<uint8_t> encodeCache(const CacheKey &key, const std::vector<std::string> &urls);

// Returns false, leaving `urls` as it is, when the content is corrupt, has another format
// or was written for another key.
bool decodeCache(const uint8_t *data, size_t size, const CacheKey &key,
                 std::vector<std::string> &urls);

}  // namespace device_core
