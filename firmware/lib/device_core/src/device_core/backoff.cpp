#include "backoff.h"

namespace device_core {

namespace {

constexpr uint32_t kFirstBaseMs = 1000;
constexpr uint32_t kLastBaseMs = 24000;

}  // namespace

uint32_t Backoff::nextDelayMs(uint32_t random) {
  uint32_t base = kFirstBaseMs << attempt_;
  if (base >= kLastBaseMs) {
    base = kLastBaseMs;
  } else {
    attempt_++;
  }
  return base + random % (base / 4 + 1);
}

bool shouldRetryAfter(uint8_t errorCode) { return errorCode != 0x04 && errorCode != 0x09; }

}  // namespace device_core
