#pragma once

#include <cstdint>

namespace device_core {

// Delay before the next connection attempt: 1, 2, 4, 8, 16 then 24 s, each
// lengthened by a random part of up to a quarter. The base stops at 24 s so that
// the longest delay is 30 s and still random: devices cut off together do not
// come back together.
class Backoff {
 public:
  // `random` is any uniformly distributed 32-bit number.
  uint32_t nextDelayMs(uint32_t random);

  // To be called once a session has proved stable, see kStableSessionMs.
  void reset() { attempt_ = 0; }

 private:
  uint8_t attempt_ = 0;
};

// How long a session must display before the delays start again from 1 s. Without
// it, a renderer that accepts a device then drops it would be retried every second.
constexpr uint32_t kStableSessionMs = 10000;

// Whether to try again after this ERROR. A refused or revoked token is not sent
// again (ADR-0021); an expired lease, 0x0A, is transient (ADR-0015).
bool shouldRetryAfter(uint8_t errorCode);

}  // namespace device_core
