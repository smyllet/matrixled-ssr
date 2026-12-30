#include "addresses.h"

namespace device_core {

std::vector<Url> selectAddresses(const std::vector<std::string> &urls) {
  Scheme wanted = Scheme::Ws;
  for (const std::string &text : urls) {
    if (schemeOf(text) == Scheme::Wss) wanted = Scheme::Wss;
  }

  std::vector<Url> selected;
  for (const std::string &text : urls) {
    Url url;
    if (schemeOf(text) == wanted && parseUrl(text, url)) selected.push_back(url);
  }
  return selected;
}

}  // namespace device_core
