#include "platform_client.h"

#include <Arduino.h>
#include <HTTPClient.h>
#include <NetworkClientSecure.h>
#include <device_core/bootstrap.h>

#include <memory>

namespace {

constexpr int32_t kConnectTimeoutMs = 5000;
constexpr uint32_t kHandshakeTimeoutS = 10;
// Without a single byte.
constexpr uint16_t kSilenceTimeoutMs = 5000;
// For the whole body: a server sending one byte at a time never goes silent.
constexpr uint32_t kBodyTimeoutMs = 10000;

// Collects the body, and stops HTTPClient by refusing to write more. getString() has no
// limit, and the size is not known in advance when the body is chunked.
class BoundedBody : public Stream {
 public:
  explicit BoundedBody(std::string &out) : out_(out), startedAt_(millis()) {}

  size_t write(const uint8_t *data, size_t size) override {
    if (out_.size() + size > device_core::kMaxBootstrapBodySize) return 0;
    if (millis() - startedAt_ > kBodyTimeoutMs) return 0;
    out_.append(reinterpret_cast<const char *>(data), size);
    return size;
  }
  size_t write(uint8_t byte) override { return write(&byte, 1); }

  int available() override { return 0; }
  int read() override { return -1; }
  int peek() override { return -1; }

 private:
  std::string &out_;
  uint32_t startedAt_;
};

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
  http.setReuse(false);
  // A redirection would send the token elsewhere.
  http.setFollowRedirects(HTTPC_DISABLE_FOLLOW_REDIRECTS);
  http.setConnectTimeout(kConnectTimeoutMs);
  http.setTimeout(kSilenceTimeoutMs);
  http.setAuthorizationType("Bearer");
  http.setAuthorization(token);

  reply.status = http.GET();
  if (reply.status == HTTP_CODE_OK) {
    BoundedBody body(reply.body);
    const int written = http.writeToStream(&body);
    if (written < 0) reply.status = written;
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
