// Adapter between the board and lib/device_core: WiFi, the platform, the renderer, the
// panel, the status pixel and the serial log. The decisions on addresses, messages,
// pixels and delays are in the library, where they are tested.
#include <Adafruit_NeoPixel.h>
#include <Adafruit_Protomatter.h>
#include <Arduino.h>
#include <WiFi.h>
#include <device_core/addresses.h>
#include <device_core/backoff.h>
#include <device_core/bootstrap.h>
#include <device_core/bootstrap_schedule.h>
#include <device_core/codec.h>
#include <device_core/display.h>
#include <device_core/session.h>
#include <device_core/url.h>

#include "cache_store.h"
#include "platform_client.h"
#include "renderer_socket.h"

#if !__has_include("settings.h")
#error "Copy include/settings.example.h to include/settings.h and fill it in."
#endif
#include "settings.h"

using namespace device_core;

constexpr uint16_t kFirmwareVersion = 0x0001;  // 0.1
constexpr DeviceHello kHello = {kFirmwareVersion, kPanelWidth,  kPanelHeight,
                                kPanelTypeHub75,  /*flags=*/0, DEVICE_TOKEN};

constexpr uint32_t kTestPatternMs = 3000;
constexpr uint8_t kTestPatternBrightness = 64;
constexpr uint32_t kWifiTimeoutMs = 15000;
constexpr uint32_t kConfigTimeoutMs = 10000;
constexpr uint32_t kFrameLogIntervalMs = 5000;

// A dead link shows no other sign when the renderer is unplugged: two pings
// without an answer close the connection, about 20 s after the loss.
constexpr uint32_t kPingIntervalMs = 10000;
constexpr uint32_t kPongTimeoutMs = 5000;
constexpr uint8_t kMissedPongs = 2;

// The library reconnects on its own once this delay has passed since a loss. With 0
// it does so within the loop() that notices the loss, which would then go unseen.
// Below the shortest retry delay, so that it never holds back an attempt.
constexpr uint32_t kLibraryReconnectMs = 500;

// Status pixel, as 0xRRGGBB. Documented in README.md.
constexpr uint32_t kYellow = 0x141000;
constexpr uint32_t kCyan = 0x001014;
constexpr uint32_t kBlue = 0x000018;
constexpr uint32_t kPurple = 0x100014;
constexpr uint32_t kGreen = 0x001400;
constexpr uint32_t kOrange = 0x180600;
constexpr uint32_t kRed = 0x180000;

// Wiring of the MatrixPortal S3, see docs/HARDWARE.md.
uint8_t rgbPins[] = {42, 41, 40, 38, 39, 37};
uint8_t addrPins[] = {45, 36, 48, 35};
constexpr uint8_t kClockPin = 2;
constexpr uint8_t kLatchPin = 47;
constexpr uint8_t kOutputEnablePin = 14;
constexpr uint8_t kStatusPixelPin = 4;
// 6 would only add shades of green, for half the refresh rate: see docs/HARDWARE.md.
constexpr uint8_t kBitDepth = 5;

enum class Phase { WifiConnecting, RendererConnecting, Handshake, Displaying, Waiting };

Adafruit_Protomatter matrix(kPanelWidth, kBitDepth, 1, rgbPins, sizeof(addrPins), addrPins,
                            kClockPin, kLatchPin, kOutputEnablePin, true);
Adafruit_NeoPixel statusPixel(1, kStatusPixelPin, NEO_GRB + NEO_KHZ800);
RendererSocket renderer;
Session session;
Backoff backoff;
Bootstrap bootstrap(cacheKey(PLATFORM_URL, DEVICE_TOKEN, {kPanelWidth, kPanelHeight}));
BootstrapSchedule schedule;
Url platform;
// Empty until the platform, or the cache, has given them.
AddressList addresses;

Phase phase = Phase::Waiting;
uint32_t phaseStartedAt = 0;
uint32_t retryDelayMs = 0;
uint32_t frameCount = 0;
uint32_t frameCountStartedAt = 0;
// Set when a message ends the connection. The socket is closed after its loop():
// the library is still using it while it delivers a message.
bool connectionRefused = false;

void setStatus(uint32_t color) {
  statusPixel.setPixelColor(0, color);
  statusPixel.show();
}

void enter(Phase next, uint32_t color) {
  phase = next;
  phaseStartedAt = millis();
  setStatus(color);
}

bool phaseLasted(uint32_t ms) { return millis() - phaseStartedAt >= ms; }

// Nothing can work: says why again and again, for whoever opens the monitor later.
[[noreturn]] void halt(const char *reason) {
  for (;;) {
    Serial.printf("[stop] Stopped, press RESET to try again: %s\n", reason);
    setStatus(kRed);
    delay(1000);
    setStatus(0);
    delay(1000);
  }
}

const char *schemeName(Scheme scheme) {
  switch (scheme) {
    case Scheme::Http: return "http";
    case Scheme::Https: return "https";
    case Scheme::Ws: return "ws";
    case Scheme::Wss: return "wss";
    case Scheme::Unknown: break;
  }
  return "?";
}

void logAddress(const char *label, const Url &url) {
  Serial.printf("%s %s://%s:%u%s\n", label, schemeName(url.scheme), url.host.c_str(), url.port,
                url.target.c_str());
}

// Ends the current attempt or session. The last frame stays on the panel.
void retryLater(uint32_t color) {
  if (phase == Phase::Displaying && phaseLasted(kStableSessionMs)) backoff.reset();
  const bool withoutConfig = phase == Phase::RendererConnecting || phase == Phase::Handshake;
  if (withoutConfig && WiFi.status() == WL_CONNECTED) schedule.attemptFailed();
  renderer.disconnect();
  addresses.restart();
  if (WiFi.status() != WL_CONNECTED) WiFi.disconnect();

  retryDelayMs = backoff.nextDelayMs(esp_random());
  Serial.printf("[retry] Next attempt in %.1f s\n", retryDelayMs / 1000.0);
  enter(Phase::Waiting, color);
}

void connectRenderer() {
  logAddress("[renderer] Connecting to", addresses.current());
  connectionRefused = false;
  renderer.open(addresses.current());
  enter(Phase::RendererConnecting, kBlue);
}

void logAskReason() {
  switch (schedule.reason()) {
    case AskReason::Refused:
      Serial.println("[platform] Asking again: the renderer refused the token of the device");
      break;
    case AskReason::Failures:
      Serial.printf("[platform] Asking again: %u failed attempts in a row\n",
                    kFailuresBeforeAsking);
      break;
    case AskReason::NoAddress:
    case AskReason::None:
      break;
  }
}

// Asks the platform for the addresses of the renderer, then connects to the first one.
void askPlatform() {
  logAskReason();
  logAddress("[platform] Asking", platform);
  setStatus(kCyan);
  const PlatformReply reply = requestBootstrap(platform, DEVICE_TOKEN);
  if (reply.status <= 0 && WiFi.status() != WL_CONNECTED) {
    // Says nothing about the platform: not a reason to use the cache.
    Serial.println("[wifi] Connection lost");
    retryLater(kOrange);
    return;
  }

  const BootstrapAction action =
      bootstrap.handle(reply.status, reply.body.data(), reply.body.size());
  schedule.asked(action);
  if (bootstrap.cacheChanged() && !writeCache(bootstrap.cache())) {
    Serial.println("[platform] The cache could not be written");
  }

  switch (action) {
    case BootstrapAction::UseResponse:
      Serial.println("[platform] Renderer address received");
      break;
    case BootstrapAction::UseCache:
      Serial.printf("[platform] No usable answer: %s. Using the last known address\n",
                    describeFailure(reply.status).c_str());
      break;
    case BootstrapAction::Unavailable:
      Serial.printf("[platform] No usable answer: %s. No known address to use\n",
                    describeFailure(reply.status).c_str());
      retryLater(kOrange);
      return;
    case BootstrapAction::NoAddress:
      Serial.println("[platform] No usable renderer address: is the renderer running?");
      retryLater(kOrange);
      return;
    case BootstrapAction::PanelMismatch: {
      const PanelSize declared = bootstrap.declaredPanel();
      Serial.printf("[platform] The device is declared as %ux%u, this firmware drives %ux%u\n",
                    declared.width, declared.height, kPanelWidth, kPanelHeight);
      retryLater(kRed);
      return;
    }
    case BootstrapAction::TokenRefused:
      halt("the platform refused DEVICE_TOKEN, check that it is the one of the device");
  }

  addresses.set(bootstrap.addresses());
  connectRenderer();
}

void connectOverWifi() {
  if (schedule.reason() == AskReason::None) {
    connectRenderer();
  } else {
    askPlatform();
  }
}

void connect() {
  if (WiFi.status() == WL_CONNECTED) {
    connectOverWifi();
    return;
  }
  Serial.printf("[wifi] Connecting to \"%s\"\n", WIFI_SSID);
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
  enter(Phase::WifiConnecting, kYellow);
}

void logRendererError(const ErrorMessage &error) {
  Serial.printf("[renderer] Refused: %s (0x%02x) \"", errorName(error.code), error.code);
  for (size_t i = 0; i < error.textLength && i < 120; i++) {
    const char c = error.text[i];
    Serial.print(c >= ' ' && c <= '~' ? c : '?');
  }
  Serial.println("\"");
}

void restartCounters() {
  frameCount = 0;
  matrix.getFrameCount();  // Reading it resets it.
  frameCountStartedAt = millis();
}

void onMessage(const uint8_t *data, size_t size) {
  const Outcome outcome = session.receive(data, size, matrix.getBuffer());
  if (outcome.redrawn) matrix.show();

  switch (outcome.event) {
    case Event::Configured: {
      const Config &config = session.config();
      Serial.printf("[renderer] CONFIG received: %ux%u, brightness %u, %u FPS\n", config.width,
                    config.height, config.brightness, config.targetFps);
      schedule.configReceived();
      if (phase == Phase::Handshake) {
        restartCounters();
        enter(Phase::Displaying, kGreen);
      }
      break;
    }
    case Event::FrameDrawn:
      frameCount++;
      break;
    case Event::Refused:
      logRendererError(outcome.error);
      connectionRefused = true;
      schedule.errorReceived(outcome.error.code);
      break;
    case Event::Rejected:
      Serial.printf("[renderer] Invalid message: %s, type 0x%02x, %u bytes\n",
                    rejectName(outcome.reject), size > 0 ? data[0] : 0,
                    static_cast<unsigned>(size));
      connectionRefused = true;
      break;
    case Event::Unexpected:
      Serial.printf("[renderer] Unexpected message: type 0x%02x\n", size > 0 ? data[0] : 0);
      connectionRefused = true;
      break;
  }
}

void onSocketEvent(WStype_t type, uint8_t *payload, size_t size) {
  switch (type) {
    case WStype_BIN:
      onMessage(payload, size);
      break;
    case WStype_TEXT:
    case WStype_FRAGMENT_TEXT_START:
    case WStype_FRAGMENT_BIN_START:
      Serial.println("[renderer] Text or fragmented message: not supported");
      connectionRefused = true;
      break;
    default:
      break;
  }
}

void sendHello() {
  uint8_t message[kMaxDeviceHelloSize];
  const size_t size = encodeDeviceHello(kHello, message, sizeof(message));
  session.open();
  renderer.sendBIN(message, size);
  Serial.println("[renderer] Connected, DEVICE_HELLO sent, waiting for CONFIG");
  enter(Phase::Handshake, kPurple);
}

void logFrames() {
  const uint32_t elapsed = millis() - frameCountStartedAt;
  if (elapsed < kFrameLogIntervalMs) return;
  // Protomatter calls "frame" one full scan of the panel, whatever it displays.
  const uint32_t refreshes = matrix.getFrameCount();
  Serial.printf("[display] %lu frames in %.1f s, panel refreshed at %.0f Hz\n",
                static_cast<unsigned long>(frameCount), elapsed / 1000.0,
                refreshes * 1000.0 / elapsed);
  restartCounters();
}

void setup() {
  Serial.begin(115200);
  statusPixel.begin();

  const ProtomatterStatus status = matrix.begin();
  if (status != PROTOMATTER_OK) {
    Serial.printf("[boot] Protomatter status %d\n", static_cast<int>(status));
    halt("the panel driver did not start");
  }
  drawTestPattern(kPanelWidth, kPanelHeight, kTestPatternBrightness, matrix.getBuffer());
  matrix.show();

  uint8_t message[kMaxDeviceHelloSize];
  if (encodeDeviceHello(kHello, message, sizeof(message)) == 0) {
    halt("DEVICE_TOKEN must be ASCII, 255 characters at most");
  }
  if (!bootstrapUrl(PLATFORM_URL, platform)) {
    halt("PLATFORM_URL must look like http://192.168.1.10:3000, with nothing after the port");
  }
  bootstrap.load(readCache());

  WiFi.persistent(false);
  WiFi.mode(WIFI_STA);
  // The backoff decides when to retry, not the WiFi library.
  WiFi.setAutoReconnect(false);
  // WIFI_PS_NONE: power saving delays packets, which shows as jitter.
  WiFi.setSleep(false);

  // The library sets TCP_NODELAY itself, and answers pings.
  renderer.setReconnectInterval(kLibraryReconnectMs);
  renderer.enableHeartbeat(kPingIntervalMs, kPongTimeoutMs, kMissedPongs);
  renderer.onEvent(onSocketEvent);

  delay(kTestPatternMs);
  Serial.printf("[boot] Firmware %u.%u, %ux%u panel, test pattern displayed\n",
                kFirmwareVersion >> 8, kFirmwareVersion & 0xff, kPanelWidth, kPanelHeight);
  connect();
}

void loop() {
  if (phase == Phase::Waiting) {
    if (phaseLasted(retryDelayMs)) connect();
    delay(1);
    return;
  }

  if (phase == Phase::WifiConnecting) {
    if (WiFi.status() == WL_CONNECTED) {
      Serial.printf("[wifi] Connected, address %s\n", WiFi.localIP().toString().c_str());
      connectOverWifi();
    } else if (phaseLasted(kWifiTimeoutMs)) {
      Serial.println(WiFi.status() == WL_NO_SSID_AVAIL
                         ? "[wifi] Network not found: check WIFI_SSID, 2.4 GHz only"
                         : "[wifi] Not connected: check WIFI_SSID and WIFI_PASSWORD");
      retryLater(kOrange);
    }
    delay(1);
    return;
  }

  if (WiFi.status() != WL_CONNECTED) {
    Serial.println("[wifi] Connection lost");
    retryLater(kOrange);
    return;
  }

  renderer.loop();

  if (connectionRefused) {
    retryLater(kRed);
  } else if (renderer.closed() && phase == Phase::RendererConnecting) {
    Serial.println(addresses.current().encrypted()
                       ? "[renderer] Unreachable, or its certificate is refused"
                       : "[renderer] Unreachable");
    if (addresses.next()) {
      connectRenderer();
    } else {
      retryLater(kOrange);
    }
  } else if (renderer.closed()) {
    Serial.println("[renderer] Connection lost");
    retryLater(kOrange);
  } else if (phase == Phase::RendererConnecting) {
    if (renderer.isConnected()) sendHello();
  } else if (phase == Phase::Handshake) {
    if (phaseLasted(kConfigTimeoutMs)) {
      Serial.println("[renderer] No CONFIG received");
      retryLater(kOrange);
    }
  } else {
    logFrames();
  }
}
