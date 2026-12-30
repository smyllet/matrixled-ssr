// Where the bootstrap response is kept: one entry in NVS, whose content is opaque here.
#pragma once

#include <cstdint>
#include <vector>

// Empty when there is nothing, or nothing readable.
std::vector<uint8_t> readCache();

// Erases the entry when `cache` is empty. Returns false when the flash refuses.
bool writeCache(const std::vector<uint8_t> &cache);
