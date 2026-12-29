#include "codec.h"

#include <cstring>

namespace device_core {

namespace {

constexpr size_t kHelloHeaderSize = 11;
constexpr size_t kConfigSize = 10;
constexpr size_t kFrameHeaderSize = 9;
constexpr size_t kDeltaHeaderSize = 7;
constexpr size_t kDeltaEntrySize = 5;
constexpr size_t kErrorHeaderSize = 4;

constexpr uint8_t kMaxTargetFps = 60;

uint16_t readU16(const uint8_t *data) {
  return static_cast<uint16_t>(data[0] | (data[1] << 8));
}

uint32_t readU32(const uint8_t *data) {
  return static_cast<uint32_t>(readU16(data)) | (static_cast<uint32_t>(readU16(data + 2)) << 16);
}

void writeU16(uint8_t *out, uint16_t value) {
  out[0] = static_cast<uint8_t>(value & 0xff);
  out[1] = static_cast<uint8_t>(value >> 8);
}

Reject checkType(const uint8_t *data, size_t size, uint8_t type) {
  if (size == 0) return Reject::WrongSize;
  if (data[0] != type) return Reject::WrongType;
  return Reject::None;
}

}  // namespace

const char *rejectName(Reject reason) {
  switch (reason) {
    case Reject::None: return "none";
    case Reject::WrongSize: return "wrong_size";
    case Reject::WrongType: return "wrong_type";
    case Reject::UnsupportedVersion: return "unsupported_version";
    case Reject::GeometryMismatch: return "geometry_mismatch";
    case Reject::InvalidValue: return "invalid_value";
  }
  return "unknown";
}

size_t encodeDeviceHello(const DeviceHello &hello, uint8_t *out, size_t capacity) {
  const size_t tokenLength = strlen(hello.token);
  if (tokenLength > kMaxTokenLength || kHelloHeaderSize + tokenLength > capacity) return 0;
  for (size_t i = 0; i < tokenLength; i++) {
    if (static_cast<uint8_t>(hello.token[i]) > 0x7f) return 0;
  }

  out[0] = kTypeDeviceHello;
  out[1] = kProtocolVersion;
  writeU16(out + 2, hello.firmwareVersion);
  writeU16(out + 4, hello.declaredWidth);
  writeU16(out + 6, hello.declaredHeight);
  out[8] = hello.panelType;
  out[9] = hello.flags;
  out[10] = static_cast<uint8_t>(tokenLength);
  memcpy(out + kHelloHeaderSize, hello.token, tokenLength);
  return kHelloHeaderSize + tokenLength;
}

Reject decodeConfig(const uint8_t *data, size_t size, Config &out) {
  const Reject type = checkType(data, size, kTypeConfig);
  if (type != Reject::None) return type;

  // Before the size: another version may have another layout.
  if (size > 1 && data[1] != kProtocolVersion) return Reject::UnsupportedVersion;
  if (size != kConfigSize) return Reject::WrongSize;

  const uint8_t targetFps = data[7];
  if (targetFps < 1 || targetFps > kMaxTargetFps) return Reject::InvalidValue;

  out.protocolVersion = data[1];
  out.width = readU16(data + 2);
  out.height = readU16(data + 4);
  out.brightness = data[6];
  out.targetFps = targetFps;
  out.statusIntervalS = readU16(data + 8);
  return Reject::None;
}

Reject decodeFullFrame(const uint8_t *data, size_t size, uint16_t width, uint16_t height,
                       FullFrame &out) {
  const Reject type = checkType(data, size, kTypeFullFrame);
  if (type != Reject::None) return type;
  if (size < kFrameHeaderSize) return Reject::WrongSize;

  const uint16_t frameWidth = readU16(data + 5);
  const uint16_t frameHeight = readU16(data + 7);

  // 64 bits: the product of two u16 and 3 overflows the 32-bit size_t of the board.
  const uint64_t expected =
      kFrameHeaderSize + static_cast<uint64_t>(frameWidth) * frameHeight * 3;
  if (size != expected) return Reject::WrongSize;
  if (frameWidth != width || frameHeight != height) return Reject::GeometryMismatch;

  out.sequence = readU32(data + 1);
  out.width = frameWidth;
  out.height = frameHeight;
  out.pixels = data + kFrameHeaderSize;
  return Reject::None;
}

Reject decodeDeltaFrame(const uint8_t *data, size_t size, uint16_t width, uint16_t height,
                        DeltaFrame &out) {
  const Reject type = checkType(data, size, kTypeDeltaFrame);
  if (type != Reject::None) return type;
  if (size < kDeltaHeaderSize) return Reject::WrongSize;

  const DeltaFrame frame = {readU32(data + 1), readU16(data + 5), data + kDeltaHeaderSize};
  if (size != kDeltaHeaderSize + frame.count * kDeltaEntrySize) return Reject::WrongSize;

  // 32 bits: a 256x256 panel has one pixel more than a u16 can count.
  const uint32_t pixelCount = static_cast<uint32_t>(width) * height;
  for (uint16_t i = 0; i < frame.count; i++) {
    if (deltaEntry(frame, i).index >= pixelCount) return Reject::GeometryMismatch;
  }

  out = frame;
  return Reject::None;
}

DeltaEntry deltaEntry(const DeltaFrame &frame, uint16_t position) {
  const uint8_t *entry = frame.entries + position * kDeltaEntrySize;
  return {readU16(entry), {entry[2], entry[3], entry[4]}};
}

Reject decodeError(const uint8_t *data, size_t size, ErrorMessage &out) {
  const Reject type = checkType(data, size, kTypeError);
  if (type != Reject::None) return type;
  if (size < kErrorHeaderSize) return Reject::WrongSize;

  const size_t textLength = readU16(data + 2);
  if (size != kErrorHeaderSize + textLength) return Reject::WrongSize;
  if (data[1] == 0) return Reject::InvalidValue;

  out.code = data[1];
  out.text = reinterpret_cast<const char *>(data + kErrorHeaderSize);
  out.textLength = textLength;
  return Reject::None;
}

const char *errorName(uint8_t code) {
  switch (code) {
    case 0x01: return "malformed message";
    case 0x02: return "frame too large";
    case 0x03: return "geometry mismatch";
    case 0x04: return "authentication refused";
    case 0x05: return "authentication timeout";
    case 0x06: return "unsupported protocol version";
    case 0x07: return "out of memory";
    case 0x08: return "connection replaced by a newer one";
    case 0x09: return "unknown or revoked device";
    case 0x0a: return "lease expired";
    default: return "unknown error";
  }
}

}  // namespace device_core
