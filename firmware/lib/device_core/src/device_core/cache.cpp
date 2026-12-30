#include "cache.h"

#include <utility>

namespace device_core {

namespace {

// Layout, little-endian: "MB", format u8, fingerprint u64, width u16, height u16, count u8,
// then for each address its length u16 and its bytes, and last a checksum u64 of all that
// precedes. Any change to it needs another format number.
constexpr uint8_t kFormat = 1;
constexpr size_t kHeaderSize = 16;
constexpr size_t kChecksumSize = 8;

// FNV-1a.
constexpr uint64_t kHashStart = 0xcbf29ce484222325;

uint64_t hash(const uint8_t *data, size_t size, uint64_t value = kHashStart) {
  for (size_t i = 0; i < size; i++) {
    value = (value ^ data[i]) * 0x100000001b3;
  }
  return value;
}

uint64_t hash(std::string_view text, uint64_t value) {
  return hash(reinterpret_cast<const uint8_t *>(text.data()), text.size(), value);
}

void append(std::vector<uint8_t> &out, uint64_t value, size_t bytes) {
  for (size_t i = 0; i < bytes; i++) out.push_back(static_cast<uint8_t>(value >> (8 * i)));
}

uint64_t read(const uint8_t *data, size_t bytes) {
  uint64_t value = 0;
  for (size_t i = 0; i < bytes; i++) value |= static_cast<uint64_t>(data[i]) << (8 * i);
  return value;
}

}  // namespace

CacheKey cacheKey(std::string_view platformUrl, std::string_view token, PanelSize panel) {
  // The separator is in neither, so moving a character from one to the other changes the hash.
  const uint64_t platform = hash(platformUrl, kHashStart);
  const uint64_t separated = hash(std::string_view("\0", 1), platform);
  return {hash(token, separated), panel};
}

std::vector<uint8_t> encodeCache(const CacheKey &key, const std::vector<std::string> &urls) {
  if (urls.empty() || urls.size() > kMaxAddresses) return {};

  std::vector<uint8_t> out = {'M', 'B', kFormat};
  append(out, key.fingerprint, 8);
  append(out, key.panel.width, 2);
  append(out, key.panel.height, 2);
  append(out, urls.size(), 1);
  for (const std::string &url : urls) {
    if (url.size() > UINT16_MAX) return {};
    append(out, url.size(), 2);
    out.insert(out.end(), url.begin(), url.end());
  }
  append(out, hash(out.data(), out.size()), kChecksumSize);
  return out;
}

bool decodeCache(const uint8_t *data, size_t size, const CacheKey &key,
                 std::vector<std::string> &urls) {
  if (size < kHeaderSize + kChecksumSize) return false;
  if (data[0] != 'M' || data[1] != 'B' || data[2] != kFormat) return false;

  const size_t end = size - kChecksumSize;
  if (read(data + end, kChecksumSize) != hash(data, end)) return false;

  const PanelSize panel = {static_cast<uint16_t>(read(data + 11, 2)),
                           static_cast<uint16_t>(read(data + 13, 2))};
  if (read(data + 3, 8) != key.fingerprint || !(panel == key.panel)) return false;

  const size_t count = data[15];
  if (count == 0 || count > kMaxAddresses) return false;

  std::vector<std::string> decoded;
  size_t offset = kHeaderSize;
  for (size_t i = 0; i < count; i++) {
    if (end - offset < 2) return false;
    const size_t length = read(data + offset, 2);
    offset += 2;
    if (end - offset < length) return false;
    decoded.emplace_back(reinterpret_cast<const char *>(data + offset), length);
    offset += length;
  }
  if (offset != end) return false;

  urls = std::move(decoded);
  return true;
}

}  // namespace device_core
