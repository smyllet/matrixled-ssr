// Copy this file to settings.h, which git ignores, then fill it in.
#pragma once

// 2.4 GHz only: the ESP32-S3 does not see a 5 GHz network. Leave the password
// empty for an open network.
#define WIFI_SSID "my-network"
#define WIFI_PASSWORD "my-password"

// The computer running the renderer, by its address on the local network.
#define RENDERER_HOST "192.168.1.10"
#define RENDERER_PORT 8889

// The token of a 64x32 device created in the dashboard, which shows it only once.
#define DEVICE_TOKEN "mxd_<prefix>_<secret>"
