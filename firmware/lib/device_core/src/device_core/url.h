// The addresses the device connects to: the platform, and its renderer.
#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace device_core {

// Longest address the platform accepts from a renderer.
constexpr size_t kMaxUrlLength = 255;

enum class Scheme : uint8_t { Unknown, Http, Https, Ws, Wss };

struct Url {
  Scheme scheme = Scheme::Unknown;
  std::string host;
  uint16_t port = 0;
  // Path and query, never empty: "/" when the address has none.
  std::string target;

  bool encrypted() const { return scheme == Scheme::Https || scheme == Scheme::Wss; }
};

// The scheme an address starts with, whether or not the rest is usable.
Scheme schemeOf(std::string_view text);

// Returns false when this firmware cannot connect to the address: unknown scheme, IPv6
// literal, credentials, fragment, non-ASCII character, or malformed.
bool parseUrl(std::string_view text, Url &out);

// Reads PLATFORM_URL and gives the address of the bootstrap. Returns false unless it is
// http:// or https://, a host, an optional port and an optional trailing slash.
bool bootstrapUrl(std::string_view platformUrl, Url &out);

}  // namespace device_core
