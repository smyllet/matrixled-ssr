// Device side of the device protocol: what a panel sends and receives. Written
// from docs/PROTOCOL-DEVICE.md alone, and free of any Arduino dependency so that
// the vectors of protocol/vectors/ run on the host.
#pragma once

#include <cstddef>
#include <cstdint>

namespace device_core {

constexpr uint8_t kProtocolVersion = 1;

constexpr uint8_t kTypeDeviceHello = 0x01;
constexpr uint8_t kTypeConfig = 0x02;
constexpr uint8_t kTypeFullFrame = 0x03;
constexpr uint8_t kTypeDeltaFrame = 0x04;
constexpr uint8_t kTypeError = 0x06;

constexpr uint8_t kPanelTypeHub75 = 0x00;

constexpr size_t kMaxTokenLength = 255;
constexpr size_t kMaxDeviceHelloSize = 11 + kMaxTokenLength;

// Named after the rejection reasons of protocol/vectors/README.md.
enum class Reject : uint8_t {
  None,
  WrongSize,
  WrongType,
  UnsupportedVersion,
  GeometryMismatch,
  InvalidValue,
};

const char *rejectName(Reject reason);

struct DeviceHello {
  uint16_t firmwareVersion;
  uint16_t declaredWidth;
  uint16_t declaredHeight;
  uint8_t panelType;
  uint8_t flags;
  const char *token;  // NUL-terminated here, sent without the terminator.
};

struct Config {
  uint8_t protocolVersion;
  uint16_t width;
  uint16_t height;
  uint8_t brightness;
  uint8_t targetFps;
  uint16_t statusIntervalS;
};

struct FullFrame {
  uint32_t sequence;
  uint16_t width;
  uint16_t height;
  const uint8_t *pixels;  // RGB888, row-major. A view on the received message.
};

struct DeltaEntry {
  uint16_t index;  // y * width + x
  uint8_t rgb[3];
};

struct DeltaFrame {
  uint32_t sequence;
  uint16_t count;
  const uint8_t *entries;  // A view on the received message, read by deltaEntry().
};

struct ErrorMessage {
  uint8_t code;
  const char *text;  // UTF-8, not terminated. A view on the received message.
  size_t textLength;
};

// Returns the size written, or 0 when the token is not ASCII, is longer than
// kMaxTokenLength, or when the message does not fit in `capacity`.
size_t encodeDeviceHello(const DeviceHello &hello, uint8_t *out, size_t capacity);

// The decoders leave `out` untouched unless they return Reject::None.
Reject decodeConfig(const uint8_t *data, size_t size, Config &out);

// `width` and `height` are the geometry received in CONFIG.
Reject decodeFullFrame(const uint8_t *data, size_t size, uint16_t width, uint16_t height,
                       FullFrame &out);

// Checks every index against the geometry received in CONFIG: once accepted, no entry
// points outside of the panel.
Reject decodeDeltaFrame(const uint8_t *data, size_t size, uint16_t width, uint16_t height,
                        DeltaFrame &out);

// `position` is below `frame.count`.
DeltaEntry deltaEntry(const DeltaFrame &frame, uint16_t position);

Reject decodeError(const uint8_t *data, size_t size, ErrorMessage &out);

// Name of an ERROR code, a separate namespace from the message types.
const char *errorName(uint8_t code);

}  // namespace device_core
