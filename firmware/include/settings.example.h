// Copy this file to settings.h, which git ignores, then fill it in.
#pragma once

// 2.4 GHz only: the ESP32-S3 does not see a 5 GHz network. Leave the password
// empty for an open network.
#define WIFI_SSID "my-network"
#define WIFI_PASSWORD "my-password"

// The platform, as opened in a browser: http:// or https://, without /api. In
// development, the computer running `pnpm dev:lan`, by its address on the local network.
// It is the only address to give: the platform tells the device where its renderer is.
#define PLATFORM_URL "http://192.168.1.10:3000"

// The token of a 64x32 device created in the dashboard, which shows it only once.
#define DEVICE_TOKEN "mxd_<prefix>_<secret>"
