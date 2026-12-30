#include "platform_client.h"

#include <Arduino.h>
#include <HTTPClient.h>
#include <NetworkClientSecure.h>
#include <device_core/body.h>
#include <device_core/bootstrap.h>
#include <lwip/sockets.h>

#include <algorithm>
#include <memory>

namespace {

constexpr int32_t kConnectTimeoutMs = 5000;
constexpr uint32_t kHandshakeTimeoutS = 10;
constexpr uint16_t kSilenceTimeoutMs = 5000;
constexpr device_core::BodyLimits kBodyLimits = {device_core::kMaxBootstrapBodySize,
                                                 kSilenceTimeoutMs, 10000};

// Over http://, connected() stays true once the server has closed properly: only an empty
// read of the socket tells.
bool canStillReceive(NetworkClient &client) {
  if (!client.connected()) return false;
  uint8_t next;
  return recv(client.fd(), &next, 1, MSG_DONTWAIT | MSG_PEEK) != 0;
}

// Returns false when the body is too large, too slow or cut. HTTPClient cannot read it: its
// own loop never ends when the server goes silent without closing.
bool readBody(NetworkClient &client, int announcedSize, std::string &out) {
  device_core::BodyReader reader(announcedSize, kBodyLimits, millis());
  uint8_t buffer[256];
  while (reader.state() == device_core::BodyState::Reading) {
    // Never asks for more than what is there: read() could block.
    const int available = client.available();
    const int received =
        available > 0
            ? client.read(buffer, std::min(static_cast<size_t>(available), sizeof(buffer)))
            : 0;
    const size_t size = received > 0 ? received : 0;
    // What has arrived may be followed by more, even once the server has closed.
    reader.update(buffer, size, size > 0 || canStillReceive(client), millis());
    if (size == 0) delay(1);
  }
  out = reader.body();
  return reader.state() == device_core::BodyState::Complete;
}

std::unique_ptr<NetworkClient> makeClient(bool encrypted) {
  if (!encrypted) return std::make_unique<NetworkClient>();
  auto client = std::make_unique<NetworkClientSecure>();
  client->useBuiltinCACertBundle();
  client->setHandshakeTimeout(kHandshakeTimeoutS);
  return client;
}

}  // namespace

PlatformReply requestBootstrap(const device_core::Url &url, const char *token) {
  PlatformReply reply = {HTTPC_ERROR_CONNECTION_REFUSED, {}};
  // Freed on return: TLS buffers take about 40 KB of internal RAM, which the connection to
  // the renderer needs next. Declared before `http`, which uses it until its destruction.
  const std::unique_ptr<NetworkClient> client = makeClient(url.encrypted());
  HTTPClient http;
  if (!http.begin(*client, url.host.c_str(), url.port, url.target.c_str(), url.encrypted())) {
    return reply;
  }
  // An HTTP/1.0 server does not send a chunked body, which readBody() would not decode.
  http.useHTTP10(true);
  // A redirection would send the token elsewhere.
  http.setFollowRedirects(HTTPC_DISABLE_FOLLOW_REDIRECTS);
  http.setConnectTimeout(kConnectTimeoutMs);
  http.setTimeout(kSilenceTimeoutMs);
  http.setAuthorizationType("Bearer");
  http.setAuthorization(token);

  reply.status = http.GET();
  if (reply.status == HTTP_CODE_OK && !readBody(*client, http.getSize(), reply.body)) {
    reply.status = HTTPC_ERROR_STREAM_WRITE;
  }
  http.end();
  return reply;
}

std::string describeFailure(int status) {
  if (status == HTTP_CODE_OK) return "invalid response";
  if (status > 0) return "HTTP " + std::to_string(status);
  if (status == HTTPC_ERROR_STREAM_WRITE) return "response too large, too slow or cut";
  return HTTPClient::errorToString(status).c_str();
}
