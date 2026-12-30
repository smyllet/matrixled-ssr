// When to ask the platform again where the renderer is, rather than going back to the
// addresses already known (ADR-0029).
#pragma once

#include <cstdint>

#include "bootstrap.h"

namespace device_core {

// Failed attempts in a row after which the renderer may have changed address.
constexpr uint8_t kFailuresBeforeAsking = 5;

enum class AskReason : uint8_t {
  // Connect to the known addresses.
  None,
  // There is no address to connect to.
  NoAddress,
  // The renderer refused the token: the device may have moved to another one.
  Refused,
  // kFailuresBeforeAsking attempts have failed since the last answer or CONFIG.
  Failures,
};

class BootstrapSchedule {
 public:
  // Why the next attempt must start with the platform, if it must.
  AskReason reason() const { return reason_; }

  // To be called with what came out of each request, even without an answer. Not when the
  // WiFi was lost meanwhile: the request is still to be made.
  void asked(BootstrapAction action);

  // To be called when no address led to a CONFIG. Losing the WiFi does not count.
  void attemptFailed();

  void configReceived();
  void errorReceived(uint8_t code);

 private:
  AskReason reason_ = AskReason::NoAddress;
  uint8_t failures_ = 0;
};

}  // namespace device_core
