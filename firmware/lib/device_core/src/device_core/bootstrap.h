// What the device does with the answer of the platform, and with the one it kept. It knows
// neither HTTP nor the flash: the caller sends the request, and stores the cache.
#pragma once

#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

#include "cache.h"
#include "url.h"

namespace device_core {

// Largest body worth reading: four addresses take less than half of it.
constexpr size_t kMaxBootstrapBodySize = 4096;

struct BootstrapResponse {
  std::vector<std::string> rendererUrls;
  PanelSize panel;
};

// Returns false, leaving `out` as it is, for anything but the documented response. The
// fields the firmware does not use, `chain` and `scene_version`, are not looked at.
bool parseBootstrapResponse(const char *body, size_t size, BootstrapResponse &out);

enum class BootstrapAction : uint8_t {
  // Connect to addresses(), which the platform has just given.
  UseResponse,
  // The platform gave no usable answer: connect to addresses(), from the cache.
  UseCache,
  // The platform gave no usable answer and there is no cache: ask again later.
  Unavailable,
  // The platform answered, with no address this firmware can use: ask again later.
  NoAddress,
  // The device is declared with another panel, see declaredPanel(): ask again later.
  PanelMismatch,
  // The platform refused the token: stop.
  TokenRefused,
};

class Bootstrap {
 public:
  explicit Bootstrap(const CacheKey &key) : key_(key) {}

  // Takes what the flash holds, whatever it is. To be called before the first answer.
  void load(std::vector<uint8_t> cache);

  // Handles one answer. `status` is the HTTP status, or 0 or less when there is no complete
  // answer: platform unreachable, timeout, body too large.
  BootstrapAction handle(int status, const char *body, size_t size);

  // In the order to try them. Valid after UseResponse and UseCache.
  const std::vector<Url> &addresses() const { return addresses_; }

  PanelSize declaredPanel() const { return declaredPanel_; }

  // Whether the last answer changed the cache: write cache() to the flash, or erase it from
  // there when it is empty.
  bool cacheChanged() const { return cacheChanged_; }
  const std::vector<uint8_t> &cache() const { return cache_; }

 private:
  BootstrapAction accept(const BootstrapResponse &response);
  BootstrapAction fallBack();

  CacheKey key_;
  std::vector<uint8_t> cache_;
  bool cacheChanged_ = false;
  // The platform has the last word: once it has given no address, or another panel, an
  // outage does not bring back the address it no longer gives.
  bool cacheOverruled_ = false;
  std::vector<Url> addresses_;
  PanelSize declaredPanel_;
};

}  // namespace device_core
