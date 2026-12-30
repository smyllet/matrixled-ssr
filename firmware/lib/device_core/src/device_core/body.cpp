#include "body.h"

namespace device_core {

BodyReader::BodyReader(int announcedSize, const BodyLimits &limits, uint32_t nowMs)
    : announcedSize_(announcedSize), limits_(limits), startedAt_(nowMs), lastDataAt_(nowMs) {
  if (announcedSize_ == 0) state_ = BodyState::Complete;
  if (announcedSize_ > 0 && static_cast<size_t>(announcedSize_) > limits_.maxSize) {
    state_ = BodyState::Failed;
  }
}

BodyState BodyReader::update(const uint8_t *data, size_t size, bool connected, uint32_t nowMs) {
  if (state_ != BodyState::Reading) return state_;

  if (size > 0) {
    if (size > limits_.maxSize - body_.size()) return state_ = BodyState::Failed;
    body_.append(reinterpret_cast<const char *>(data), size);
    lastDataAt_ = nowMs;
  }

  if (announcedSize_ > 0 && body_.size() >= static_cast<size_t>(announcedSize_)) {
    body_.resize(announcedSize_);
    return state_ = BodyState::Complete;
  }
  if (!connected) {
    return state_ = announcedSize_ < 0 ? BodyState::Complete : BodyState::Failed;
  }
  // Unsigned differences, so that the wraparound of the clock is harmless.
  if (nowMs - startedAt_ >= limits_.totalMs || nowMs - lastDataAt_ >= limits_.silenceMs) {
    return state_ = BodyState::Failed;
  }
  return state_;
}

}  // namespace device_core
