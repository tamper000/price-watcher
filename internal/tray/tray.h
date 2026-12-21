#ifndef PRICE_WATCHER_TRAY_H
#define PRICE_WATCHER_TRAY_H

void tray_init(const char *icon_dir);
void tray_set_status(const char *text);
void tray_destroy(void);

#endif
