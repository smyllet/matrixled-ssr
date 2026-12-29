// Reads the shared vectors of protocol/vectors/, straight from the repository.
#pragma once

#include <ArduinoJson.h>
#include <unity.h>

#include <algorithm>
#include <cstdint>
#include <deque>
#include <fstream>
#include <functional>
#include <string>
#include <vector>

inline JsonDocument loadVectors(const std::string &file) {
  std::ifstream input(std::string(VECTORS_DIR) + "/" + file);
  JsonDocument document;
  const DeserializationError error = deserializeJson(document, input);
  // An unreadable file must not look like a file without vectors.
  if (error || document["vectors"].size() == 0) {
    fprintf(stderr, "cannot read the vectors of %s: %s\n", file.c_str(), error.c_str());
    exit(1);
  }
  return document;
}

inline std::vector<uint8_t> fromHex(const std::string &hex) {
  std::vector<uint8_t> bytes;
  for (size_t i = 0; i < hex.size(); i += 2) {
    bytes.push_back(static_cast<uint8_t>(std::stoul(hex.substr(i, 2), nullptr, 16)));
  }
  return bytes;
}

// Runs one Unity test per vector, named after it. PlatformIO skips the results whose
// name has a space, without a warning.
inline std::function<void()> currentVector;

inline void runVectorTest(std::string name, std::function<void()> test) {
  std::replace(name.begin(), name.end(), ' ', '_');
  static std::deque<std::string> names;  // Unity keeps the pointer.
  names.push_back(name);
  currentVector = std::move(test);
  UnityDefaultTestRun([] { currentVector(); }, names.back().c_str(), __LINE__);
}
