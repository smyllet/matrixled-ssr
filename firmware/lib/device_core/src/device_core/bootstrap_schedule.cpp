#include "bootstrap_schedule.h"

namespace device_core {

void BootstrapSchedule::asked(BootstrapAction action) {
  failures_ = 0;
  switch (action) {
    case BootstrapAction::UseResponse:
      reason_ = AskReason::None;
      break;
    case BootstrapAction::UseCache:
      // The platform has not said whether the device moved: a refusal still stands.
      if (reason_ != AskReason::Refused) reason_ = AskReason::None;
      break;
    case BootstrapAction::Unavailable:
    case BootstrapAction::NoAddress:
    case BootstrapAction::PanelMismatch:
    case BootstrapAction::TokenRefused:
      reason_ = AskReason::NoAddress;
      break;
  }
}

void BootstrapSchedule::attemptFailed() {
  if (reason_ != AskReason::None) return;
  failures_++;
  if (failures_ >= kFailuresBeforeAsking) reason_ = AskReason::Failures;
}

void BootstrapSchedule::configReceived() {
  reason_ = AskReason::None;
  failures_ = 0;
}

void BootstrapSchedule::errorReceived(uint8_t code) {
  if (code == 0x04 || code == 0x09) reason_ = AskReason::Refused;
}

}  // namespace device_core
