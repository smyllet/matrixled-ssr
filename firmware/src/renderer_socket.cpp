#include "renderer_socket.h"

// The authorities of Mozilla, embedded in the ESP-IDF of the framework.
extern const uint8_t kAuthoritiesStart[] asm("_binary_x509_crt_bundle_start");
extern const uint8_t kAuthoritiesEnd[] asm("_binary_x509_crt_bundle_end");

void RendererSocket::open(const device_core::Url &url) {
  // begin() forgets the previous connection without freeing it.
  disconnect();

  // The empty subprotocol replaces the default of the library, "arduino", unknown to the
  // protocol.
  if (url.encrypted()) {
    // Without authorities, the library silently accepts any certificate: never beginSSL().
    // It keeps this pointer, and gives it to each connection it opens.
    beginSslWithBundle(url.host.c_str(), url.port, url.target.c_str(), kAuthoritiesStart,
                       static_cast<size_t>(kAuthoritiesEnd - kAuthoritiesStart), "");
  } else {
    begin(url.host.c_str(), url.port, url.target.c_str(), "");
  }
  resetHeartbeat();
}

// The library keeps the missed pongs of the previous connection, and counts one
// before the first ping unless a pong is marked as received.
void RendererSocket::resetHeartbeat() {
  _client.lastPing = millis();
  _client.pongReceived = true;
  _client.pongTimeoutCount = 0;
}
