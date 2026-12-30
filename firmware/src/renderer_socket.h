// The WebSocket to the renderer, over what the library does not expose.
#pragma once

#include <Arduino.h>
#include <WebSocketsClient.h>
#include <device_core/url.h>

class RendererSocket : public WebSocketsClient {
 public:
  // Drops the current connection, if any, and connects to `url` from the next loop().
  // Over wss://, a certificate that no known authority signed is refused.
  void open(const device_core::Url &url);

  // The library reconnects on its own schedule as long as loop() is called. The
  // state is what tells that an attempt is over, before it starts another one.
  bool closed() const { return _client.status == WSC_NOT_CONNECTED; }

 private:
  void resetHeartbeat();
};
