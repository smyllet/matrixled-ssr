#include <device_core/codec.h>

#include <cstring>

#include "../support/vectors.h"

using namespace device_core;

void setUp() {}
void tearDown() {}

// Runs every vector of a file through its decoder, accepted and rejected alike.
static void runDecoder(const std::string &criterion, const char *file,
                       std::function<Reject(const std::vector<uint8_t> &, JsonObject)> decode) {
  JsonDocument document = loadVectors(file);
  const std::string message = document["message"];
  for (JsonObject vector : document["vectors"].as<JsonArray>()) {
    const std::string name = vector["name"];
    runVectorTest(criterion + " decodes or rejects " + message + " - " + name, [&] {
      const char *expected = vector["reject"] | "none";
      const Reject actual = decode(fromHex(vector["hex"]), vector);
      TEST_ASSERT_EQUAL_STRING(expected, rejectName(actual));
    });
  }
}

static Reject checkConfig(const std::vector<uint8_t> &bytes, JsonObject vector) {
  Config config;
  const Reject reason = decodeConfig(bytes.data(), bytes.size(), config);
  if (reason != Reject::None) return reason;

  JsonObject fields = vector["fields"];
  TEST_ASSERT_FALSE(fields.isNull());
  TEST_ASSERT_EQUAL_UINT8(fields["protocol_version"], config.protocolVersion);
  TEST_ASSERT_EQUAL_UINT16(fields["width"], config.width);
  TEST_ASSERT_EQUAL_UINT16(fields["height"], config.height);
  TEST_ASSERT_EQUAL_UINT8(fields["brightness"], config.brightness);
  TEST_ASSERT_EQUAL_UINT8(fields["target_fps"], config.targetFps);
  TEST_ASSERT_EQUAL_UINT16(fields["status_interval_s"], config.statusIntervalS);
  return reason;
}

static Reject checkFullFrame(const std::vector<uint8_t> &bytes, JsonObject vector) {
  FullFrame frame;
  const Reject reason =
      decodeFullFrame(bytes.data(), bytes.size(), vector["negotiated"]["width"],
                      vector["negotiated"]["height"], frame);
  if (reason != Reject::None) return reason;

  JsonObject fields = vector["fields"];
  TEST_ASSERT_FALSE(fields.isNull());
  TEST_ASSERT_EQUAL_UINT32(fields["sequence"], frame.sequence);
  TEST_ASSERT_EQUAL_UINT16(fields["width"], frame.width);
  TEST_ASSERT_EQUAL_UINT16(fields["height"], frame.height);
  const uint8_t *pixel = frame.pixels;
  const JsonArray rows = fields["pixels"];
  for (JsonArray row : rows) {
    TEST_ASSERT_EQUAL(frame.width, row.size());
    for (JsonArray expected : row) {
      for (int channel = 0; channel < 3; channel++) {
        TEST_ASSERT_EQUAL_UINT8(expected[channel], *pixel++);
      }
    }
  }
  TEST_ASSERT_EQUAL_PTR(bytes.data() + bytes.size(), pixel);
  return reason;
}

static Reject checkDeltaFrame(const std::vector<uint8_t> &bytes, JsonObject vector) {
  DeltaFrame frame;
  const Reject reason =
      decodeDeltaFrame(bytes.data(), bytes.size(), vector["negotiated"]["width"],
                       vector["negotiated"]["height"], frame);
  if (reason != Reject::None) return reason;

  JsonObject fields = vector["fields"];
  TEST_ASSERT_FALSE(fields.isNull());
  TEST_ASSERT_EQUAL_UINT32(fields["sequence"], frame.sequence);
  const JsonArray entries = fields["entries"];
  TEST_ASSERT_EQUAL(entries.size(), frame.count);
  uint16_t position = 0;
  for (JsonObject expected : entries) {
    const DeltaEntry entry = deltaEntry(frame, position++);
    TEST_ASSERT_EQUAL_UINT16(expected["index"], entry.index);
    TEST_ASSERT_EQUAL_UINT8(expected["r"], entry.rgb[0]);
    TEST_ASSERT_EQUAL_UINT8(expected["g"], entry.rgb[1]);
    TEST_ASSERT_EQUAL_UINT8(expected["b"], entry.rgb[2]);
  }
  return reason;
}

static Reject checkError(const std::vector<uint8_t> &bytes, JsonObject vector) {
  ErrorMessage error;
  const Reject reason = decodeError(bytes.data(), bytes.size(), error);
  if (reason != Reject::None) return reason;

  JsonObject fields = vector["fields"];
  TEST_ASSERT_FALSE(fields.isNull());
  TEST_ASSERT_EQUAL_UINT8(fields["code"], error.code);
  const std::string text(error.text, error.textLength);
  TEST_ASSERT_EQUAL_STRING(fields["message"].as<const char *>(), text.c_str());
  return reason;
}

// A device never receives a DEVICE_HELLO: its rejections do not apply here.
static void runEncoder() {
  JsonDocument document = loadVectors("device_hello.json");
  for (JsonObject vector : document["vectors"].as<JsonArray>()) {
    JsonObject fields = vector["fields"];
    if (fields.isNull()) continue;

    const std::string name = vector["name"];
    runVectorTest("85-1 encodes DEVICE_HELLO - " + name, [&] {
      TEST_ASSERT_EQUAL_UINT8(fields["protocol_version"], kProtocolVersion);
      const DeviceHello hello = {fields["firmware_version"], fields["declared_width"],
                                 fields["declared_height"],  fields["panel_type"],
                                 fields["flags"],            fields["token"]};
      const std::vector<uint8_t> expected = fromHex(vector["hex"]);

      uint8_t actual[kMaxDeviceHelloSize];
      TEST_ASSERT_EQUAL(expected.size(), encodeDeviceHello(hello, actual, sizeof(actual)));
      TEST_ASSERT_EQUAL_HEX8_ARRAY(expected.data(), actual, expected.size());
    });
  }
}

static size_t encodeToken(const std::string &token, size_t capacity = kMaxDeviceHelloSize) {
  uint8_t out[kMaxDeviceHelloSize];
  const DeviceHello hello = {1, 64, 32, kPanelTypeHub75, 0, token.c_str()};
  return encodeDeviceHello(hello, out, capacity);
}

static void test_refuses_a_token_the_protocol_cannot_carry() {
  TEST_ASSERT_EQUAL(0, encodeToken(std::string(256, 'x')));
  TEST_ASSERT_EQUAL(0, encodeToken("mxd_\xc3\xa9"));
}

static void test_refuses_to_encode_past_the_buffer() {
  TEST_ASSERT_EQUAL(0, encodeToken("mxd_test", 18));
  TEST_ASSERT_EQUAL(19, encodeToken("mxd_test", 19));
}

int main() {
  UNITY_BEGIN();
  runDecoder("85-1", "config.json", checkConfig);
  runDecoder("85-1", "full_frame.json", checkFullFrame);
  runDecoder("40-1", "delta_frame.json", checkDeltaFrame);
  runDecoder("85-1", "error.json", checkError);
  runEncoder();
  RUN_TEST(test_refuses_a_token_the_protocol_cannot_carry);
  RUN_TEST(test_refuses_to_encode_past_the_buffer);
  return UNITY_END();
}
