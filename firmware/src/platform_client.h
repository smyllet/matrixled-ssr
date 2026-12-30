// The only HTTP request of the device: asking the platform where its renderer is.
#pragma once

#include <device_core/url.h>

#include <string>

struct PlatformReply {
  // The HTTP status, or an error of HTTPClient, negative, when the answer is not complete.
  int status;
  std::string body;
};

// Blocks until the answer, for about 30 s at worst. Over https://, an unverified server
// never receives the token.
PlatformReply requestBootstrap(const device_core::Url &url, const char *token);

// What went wrong, for the log.
std::string describeFailure(int status);
