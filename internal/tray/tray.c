//go:build linux

#include <libayatana-appindicator/app-indicator.h>
#include <gtk/gtk.h>
#include <stdlib.h>

#include "tray.h"

extern void goTrayOpen(void);
extern void goTrayCollect(void);
extern void goTrayQuit(void);

static AppIndicator *indicator = NULL;
static GtkWidget *status_item = NULL;

static void on_open(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    goTrayOpen();
}

static void on_collect(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    goTrayCollect();
}

static void on_quit(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    goTrayQuit();
}

static gboolean set_status_cb(gpointer data) {
    char *text = (char *)data;
    if (status_item != NULL) {
        gtk_menu_item_set_label(GTK_MENU_ITEM(status_item), text);
    }
    g_free(text);
    return G_SOURCE_REMOVE;
}

static gboolean create_cb(gpointer data) {
    char *icon_dir = (char *)data;
    if (indicator != NULL) {
        g_free(icon_dir);
        return G_SOURCE_REMOVE;
    }
    indicator = app_indicator_new("price-watcher", "price-watcher", APP_INDICATOR_CATEGORY_APPLICATION_STATUS);
    if (icon_dir != NULL && icon_dir[0] != '\0') {
        app_indicator_set_icon_theme_path(indicator, icon_dir);
    }
    app_indicator_set_title(indicator, "Price Watcher");
    app_indicator_set_icon_full(indicator, "price-watcher", "Price Watcher");

    GtkWidget *menu = gtk_menu_new();
    GtkWidget *open_item = gtk_menu_item_new_with_label("Открыть Price Watcher");
    g_signal_connect(open_item, "activate", G_CALLBACK(on_open), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), open_item);

    GtkWidget *collect_item = gtk_menu_item_new_with_label("Проверить все товары");
    g_signal_connect(collect_item, "activate", G_CALLBACK(on_collect), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), collect_item);

    gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());

    status_item = gtk_menu_item_new_with_label("Последний статус: —");
    gtk_widget_set_sensitive(status_item, FALSE);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), status_item);

    gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());

    GtkWidget *quit_item = gtk_menu_item_new_with_label("Выйти");
    g_signal_connect(quit_item, "activate", G_CALLBACK(on_quit), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), quit_item);

    gtk_widget_show_all(menu);
    app_indicator_set_menu(indicator, GTK_MENU(menu));
    app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);
    g_free(icon_dir);
    return G_SOURCE_REMOVE;
}

void tray_init(const char *icon_dir) {
    g_idle_add(create_cb, g_strdup(icon_dir != NULL ? icon_dir : ""));
}

void tray_set_status(const char *text) {
    g_idle_add(set_status_cb, g_strdup(text != NULL ? text : "—"));
}

static gboolean destroy_cb(gpointer data) {
    (void)data;
    if (indicator != NULL) {
        app_indicator_set_status(indicator, APP_INDICATOR_STATUS_PASSIVE);
        g_clear_object(&indicator);
    }
    return G_SOURCE_REMOVE;
}

void tray_destroy(void) {
    g_idle_add(destroy_cb, NULL);
}
