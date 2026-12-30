#include "url.h"

namespace device_core {

namespace {

constexpr char kBootstrapPath[] = "/api/v1/device/bootstrap";

char toLower(char c) { return c >= 'A' && c <= 'Z' ? static_cast<char>(c - 'A' + 'a') : c; }

bool equalsIgnoringCase(std::string_view text, std::string_view lower) {
  if (text.size() != lower.size()) return false;
  for (size_t i = 0; i < text.size(); i++) {
    if (toLower(text[i]) != lower[i]) return false;
  }
  return true;
}

bool isHostCharacter(char c) {
  const char lower = toLower(c);
  return (lower >= 'a' && lower <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' ||
         c == '_';
}

bool parsePort(std::string_view text, uint16_t &out) {
  uint32_t port = 0;
  for (const char c : text) {
    if (c < '0' || c > '9') return false;
    port = port * 10 + static_cast<uint32_t>(c - '0');
    if (port > 65535) return false;
  }
  if (port == 0) return false;
  out = static_cast<uint16_t>(port);
  return true;
}

}  // namespace

Scheme schemeOf(std::string_view text) {
  const size_t colon = text.find(':');
  if (colon == std::string_view::npos) return Scheme::Unknown;
  const std::string_view name = text.substr(0, colon);
  if (equalsIgnoringCase(name, "http")) return Scheme::Http;
  if (equalsIgnoringCase(name, "https")) return Scheme::Https;
  if (equalsIgnoringCase(name, "ws")) return Scheme::Ws;
  if (equalsIgnoringCase(name, "wss")) return Scheme::Wss;
  return Scheme::Unknown;
}

bool parseUrl(std::string_view text, Url &out) {
  if (text.size() > kMaxUrlLength) return false;
  for (const char c : text) {
    if (c <= ' ' || c > '~' || c == '#') return false;
  }

  Url url;
  url.scheme = schemeOf(text);
  if (url.scheme == Scheme::Unknown) return false;
  text.remove_prefix(text.find(':') + 1);
  if (text.substr(0, 2) != "//") return false;
  text.remove_prefix(2);

  const size_t authorityEnd = text.find_first_of("/?");
  const std::string_view authority = text.substr(0, authorityEnd);
  const std::string_view target =
      authorityEnd == std::string_view::npos ? "" : text.substr(authorityEnd);

  const size_t colon = authority.find(':');
  const std::string_view host = authority.substr(0, colon);
  if (host.empty()) return false;
  for (const char c : host) {
    if (!isHostCharacter(c)) return false;
  }

  url.port = url.encrypted() ? 443 : 80;
  // "host:" is valid, and means the default port.
  if (colon != std::string_view::npos && colon + 1 < authority.size() &&
      !parsePort(authority.substr(colon + 1), url.port)) {
    return false;
  }

  url.host = std::string(host);
  if (target.empty() || target[0] != '/') url.target = "/";
  url.target += target;
  out = url;
  return true;
}

bool bootstrapUrl(std::string_view platformUrl, Url &out) {
  Url url;
  if (!parseUrl(platformUrl, url)) return false;
  if (url.scheme != Scheme::Http && url.scheme != Scheme::Https) return false;
  if (url.target != "/") return false;
  url.target = kBootstrapPath;
  out = url;
  return true;
}

}  // namespace device_core
