#include "session.h"

#include <cstring>

#include "display.h"

namespace device_core {

namespace {

Outcome rejected(Reject reason) {
  Outcome outcome{Event::Rejected};
  outcome.reject = reason;
  return outcome;
}

}  // namespace

void Session::open() {
  configured_ = false;
  hasFrame_ = false;
}

Outcome Session::receive(const uint8_t *data, size_t size, uint16_t *canvas) {
  if (size == 0) return rejected(Reject::WrongSize);

  switch (data[0]) {
    case kTypeConfig: return receiveConfig(data, size, canvas);
    case kTypeFullFrame: return receiveFullFrame(data, size, canvas);
    case kTypeDeltaFrame: return receiveDeltaFrame(data, size, canvas);
    case kTypeError: {
      Outcome outcome{Event::Refused};
      const Reject reason = decodeError(data, size, outcome.error);
      return reason == Reject::None ? outcome : rejected(reason);
    }
    default: return Outcome{Event::Unexpected};
  }
}

Outcome Session::receiveConfig(const uint8_t *data, size_t size, uint16_t *canvas) {
  Config config;
  const Reject reason = decodeConfig(data, size, config);
  if (reason != Reject::None) return rejected(reason);

  // The renderer refuses a device whose declared geometry differs, and a later
  // change requires a new connection: any other geometry is an error.
  if (config.width != kPanelWidth || config.height != kPanelHeight) {
    return rejected(Reject::GeometryMismatch);
  }

  Outcome outcome{Event::Configured};
  outcome.redrawn = hasFrame_ && config.brightness != config_.brightness;
  config_ = config;
  configured_ = true;
  if (outcome.redrawn) drawPixels(frame_, kPanelPixels, config_.brightness, canvas);
  return outcome;
}

Outcome Session::receiveFullFrame(const uint8_t *data, size_t size, uint16_t *canvas) {
  if (!configured_) return Outcome{Event::Unexpected};

  FullFrame frame;
  const Reject reason = decodeFullFrame(data, size, config_.width, config_.height, frame);
  if (reason != Reject::None) return rejected(reason);

  memcpy(frame_, frame.pixels, sizeof(frame_));
  hasFrame_ = true;
  drawPixels(frame_, kPanelPixels, config_.brightness, canvas);

  Outcome outcome{Event::FrameDrawn};
  outcome.redrawn = true;
  return outcome;
}

Outcome Session::receiveDeltaFrame(const uint8_t *data, size_t size, uint16_t *canvas) {
  // Without the image it modifies, a delta means nothing.
  if (!configured_ || !hasFrame_) return Outcome{Event::Unexpected};

  DeltaFrame delta;
  const Reject reason = decodeDeltaFrame(data, size, config_.width, config_.height, delta);
  if (reason != Reject::None) return rejected(reason);

  for (uint16_t i = 0; i < delta.count; i++) {
    const DeltaEntry entry = deltaEntry(delta, i);
    memcpy(frame_ + entry.index * sizeof(entry.rgb), entry.rgb, sizeof(entry.rgb));
    drawPixels(entry.rgb, 1, config_.brightness, canvas + entry.index);
  }

  Outcome outcome{Event::FrameDrawn};
  outcome.redrawn = delta.count > 0;
  return outcome;
}

}  // namespace device_core
