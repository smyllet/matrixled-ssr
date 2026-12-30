// What the device does with each message of a connection. It knows neither the
// socket nor the panel: the caller acts on the returned event.
#pragma once

#include <cstddef>
#include <cstdint>

#include "codec.h"

namespace device_core {

constexpr uint16_t kPanelWidth = 64;
constexpr uint16_t kPanelHeight = 32;
constexpr size_t kPanelPixels = static_cast<size_t>(kPanelWidth) * kPanelHeight;

enum class Event : uint8_t {
  // CONFIG accepted. `redrawn` tells whether the canvas changed with it.
  Configured,
  // A frame was accepted. `redrawn` is false when it changes no pixel.
  FrameDrawn,
  // The renderer sent an ERROR, described by `error`: close the connection.
  Refused,
  // The message is invalid, for the reason in `reject`: close the connection.
  Rejected,
  // A type this firmware does not handle, a frame before CONFIG, or a DELTA_FRAME
  // before the first FULL_FRAME: close the connection.
  Unexpected,
};

struct Outcome {
  Event event;
  bool redrawn = false;
  Reject reject = Reject::None;
  ErrorMessage error = {};
};

class Session {
 public:
  // Forgets the previous connection. To be called when a new one opens.
  void open();

  // Handles one binary message. `canvas` holds kPanelPixels RGB565 pixels, and is
  // written only by an accepted message.
  Outcome receive(const uint8_t *data, size_t size, uint16_t *canvas);

  bool configured() const { return configured_; }
  const Config &config() const { return config_; }

 private:
  Outcome receiveConfig(const uint8_t *data, size_t size, uint16_t *canvas);
  Outcome receiveFullFrame(const uint8_t *data, size_t size, uint16_t *canvas);
  Outcome receiveDeltaFrame(const uint8_t *data, size_t size, uint16_t *canvas);

  bool configured_ = false;
  bool hasFrame_ = false;
  Config config_ = {};
  // What is displayed, before brightness: a static scene is not sent again, so a new
  // brightness has to be applied to it.
  uint8_t frame_[kPanelPixels * 3] = {};
};

}  // namespace device_core
