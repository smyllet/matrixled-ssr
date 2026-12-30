// Which addresses of the renderer to try, and in which order.
#pragma once

#include <cstddef>
#include <string>
#include <utility>
#include <vector>

#include "url.h"

namespace device_core {

// Keeps the wss:// addresses if there is any, the ws:// ones otherwise, in the order of
// the list. A single wss:// rules out every ws://, even when this firmware cannot use it:
// the token must not leave in clear because of an address it could not read (ADR-0028).
std::vector<Url> selectAddresses(const std::vector<std::string> &urls);

// Goes through the addresses, one connection attempt each.
class AddressList {
 public:
  void set(std::vector<Url> addresses) {
    addresses_ = std::move(addresses);
    index_ = 0;
  }

  bool empty() const { return addresses_.empty(); }

  // Must not be called on an empty list.
  const Url &current() const { return addresses_[index_]; }

  // To be called when the current address did not open. Returns false once the list is
  // exhausted: wait before trying again.
  bool next() {
    if (index_ + 1 >= addresses_.size()) return false;
    index_++;
    return true;
  }

  // Back to the first address.
  void restart() { index_ = 0; }

 private:
  std::vector<Url> addresses_;
  size_t index_ = 0;
};

}  // namespace device_core
