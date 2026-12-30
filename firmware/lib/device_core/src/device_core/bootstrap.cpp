#include "bootstrap.h"

#include <ArduinoJson.h>

#include <utility>

#include "addresses.h"

namespace device_core {

bool parseBootstrapResponse(const char *body, size_t size, BootstrapResponse &out) {
  JsonDocument document;
  if (deserializeJson(document, body, size)) return false;

  const JsonVariantConst data = document["data"];
  const JsonVariantConst urls = data["renderer_urls"];
  const JsonVariantConst width = data["panel"]["width"];
  const JsonVariantConst height = data["panel"]["height"];
  if (!urls.is<JsonArrayConst>() || urls.size() > kMaxAddresses) return false;
  if (!width.is<uint16_t>() || !height.is<uint16_t>()) return false;

  BootstrapResponse response;
  for (const JsonVariantConst url : urls.as<JsonArrayConst>()) {
    if (!url.is<const char *>()) return false;
    const JsonString text = url.as<JsonString>();
    response.rendererUrls.emplace_back(text.c_str(), text.size());
  }
  response.panel = {width.as<uint16_t>(), height.as<uint16_t>()};
  out = std::move(response);
  return true;
}

void Bootstrap::load(std::vector<uint8_t> cache) { cache_ = std::move(cache); }

BootstrapAction Bootstrap::handle(int status, const char *body, size_t size) {
  cacheChanged_ = false;
  addresses_.clear();

  if (status == 401) {
    cache_.clear();
    cacheChanged_ = true;
    return BootstrapAction::TokenRefused;
  }

  BootstrapResponse response;
  if (status == 200 && size <= kMaxBootstrapBodySize &&
      parseBootstrapResponse(body, size, response)) {
    return accept(response);
  }
  return fallBack();
}

BootstrapAction Bootstrap::accept(const BootstrapResponse &response) {
  cacheOverruled_ = true;
  declaredPanel_ = response.panel;
  if (!(response.panel == key_.panel)) return BootstrapAction::PanelMismatch;

  addresses_ = selectAddresses(response.rendererUrls);
  if (addresses_.empty()) return BootstrapAction::NoAddress;

  std::vector<uint8_t> encoded = encodeCache(key_, response.rendererUrls);
  cacheChanged_ = encoded != cache_;
  cache_ = std::move(encoded);
  cacheOverruled_ = false;
  return BootstrapAction::UseResponse;
}

BootstrapAction Bootstrap::fallBack() {
  std::vector<std::string> urls;
  if (cacheOverruled_ || !decodeCache(cache_.data(), cache_.size(), key_, urls)) {
    return BootstrapAction::Unavailable;
  }
  addresses_ = selectAddresses(urls);
  return addresses_.empty() ? BootstrapAction::Unavailable : BootstrapAction::UseCache;
}

}  // namespace device_core
