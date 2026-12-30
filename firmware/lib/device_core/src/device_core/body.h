// When to stop reading the body of an answer. The caller owns the connection and the clock.
#pragma once

#include <cstddef>
#include <cstdint>
#include <string>

namespace device_core {

struct BodyLimits {
  size_t maxSize;
  // Without a single byte.
  uint32_t silenceMs;
  // For the whole body: a server sending one byte at a time never goes silent.
  uint32_t totalMs;
};

enum class BodyState : uint8_t {
  Reading,
  Complete,
  // Too large, too slow or cut.
  Failed,
};

class BodyReader {
 public:
  // `announcedSize` is the Content-Length, or negative without one: the body then ends when
  // the server closes the connection.
  BodyReader(int announcedSize, const BodyLimits &limits, uint32_t nowMs);

  // To be called on every turn, with what has just arrived, even nothing. `connected` is
  // whether more can still come.
  BodyState update(const uint8_t *data, size_t size, bool connected, uint32_t nowMs);

  BodyState state() const { return state_; }
  const std::string &body() const { return body_; }

 private:
  int announcedSize_;
  BodyLimits limits_;
  uint32_t startedAt_;
  uint32_t lastDataAt_;
  BodyState state_ = BodyState::Reading;
  std::string body_;
};

}  // namespace device_core
