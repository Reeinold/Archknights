#ifndef ARKNIGHTS_TRAY_H
#define ARKNIGHTS_TRAY_H

#include <stdint.h>

typedef void (*TrayCallback)(int action_id);
typedef void (*TrayLogCallback)(const char *msg);

#define TRAY_ACTION_ACTIVATE 0
#define TRAY_ACTION_RUN      1
#define TRAY_ACTION_SHOW     2
#define TRAY_ACTION_QUIT     4

// Starts the D-Bus StatusNotifierItem + com.canonical.dbusmenu tray service.
// Provides IconName/IconThemePath for bars that prefer themed icons plus 3 standard
// ARGB32 pixmap sizes (24, 32, 64) for crisp rendering and fallback in Waybar/Quickshell.
void tray_init(
    const char *icon_name,
    const char *icon_theme_path,
    const unsigned char *argb24,
    const unsigned char *argb32,
    const unsigned char *argb64,
    TrayCallback cb,
    TrayLogCallback log_cb
);

// Updates tray menu labels (thread-safe via g_idle_add).
void tray_update_labels(const char *run_label, const char *show_label, const char *quit_label);

// Returns 1 if StatusNotifierWatcher (e.g. Waybar tray) is currently active & registered.
int tray_is_active(void);

// Cleans up D-Bus registrations on app shutdown.
void tray_shutdown(void);

#endif
