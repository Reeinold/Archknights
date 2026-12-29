#include "tray.h"
#include <gio/gio.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static const gchar SNI_INTROSPECTION_XML[] =
    "<node>"
    "  <interface name='org.kde.StatusNotifierItem'>"
    "    <property name='Category' type='s' access='read'/>"
    "    <property name='Id' type='s' access='read'/>"
    "    <property name='Title' type='s' access='read'/>"
    "    <property name='Status' type='s' access='read'/>"
    "    <property name='WindowId' type='i' access='read'/>"
    "    <property name='IconThemePath' type='s' access='read'/>"
    "    <property name='IconName' type='s' access='read'/>"
    "    <property name='IconPixmap' type='a(iiay)' access='read'/>"
    "    <property name='OverlayIconName' type='s' access='read'/>"
    "    <property name='OverlayIconPixmap' type='a(iiay)' access='read'/>"
    "    <property name='AttentionIconName' type='s' access='read'/>"
    "    <property name='AttentionIconPixmap' type='a(iiay)' access='read'/>"
    "    <property name='AttentionMovieName' type='s' access='read'/>"
    "    <property name='ToolTip' type='(sa(iiay)ss)' access='read'/>"
    "    <property name='ItemIsMenu' type='b' access='read'/>"
    "    <property name='Menu' type='o' access='read'/>"
    "    <method name='Activate'>"
    "      <arg name='x' type='i' direction='in'/>"
    "      <arg name='y' type='i' direction='in'/>"
    "    </method>"
    "    <method name='SecondaryActivate'>"
    "      <arg name='x' type='i' direction='in'/>"
    "      <arg name='y' type='i' direction='in'/>"
    "    </method>"
    "    <method name='ContextMenu'>"
    "      <arg name='x' type='i' direction='in'/>"
    "      <arg name='y' type='i' direction='in'/>"
    "    </method>"
    "    <method name='Scroll'>"
    "      <arg name='delta' type='i' direction='in'/>"
    "      <arg name='orientation' type='s' direction='in'/>"
    "    </method>"
    "    <signal name='NewTitle'/>"
    "    <signal name='NewIcon'/>"
    "    <signal name='NewAttentionIcon'/>"
    "    <signal name='NewOverlayIcon'/>"
    "    <signal name='NewIconThemePath'>"
    "      <arg name='icon_theme_path' type='s'/>"
    "    </signal>"
    "    <signal name='NewToolTip'/>"
    "    <signal name='NewStatus'>"
    "      <arg name='status' type='s'/>"
    "    </signal>"
    "  </interface>"
    "</node>";

static const gchar DBUSMENU_INTROSPECTION_XML[] =
    "<node>"
    "  <interface name='com.canonical.dbusmenu'>"
    "    <property name='Version' type='u' access='read'/>"
    "    <property name='TextDirection' type='s' access='read'/>"
    "    <property name='Status' type='s' access='read'/>"
    "    <property name='IconThemePath' type='as' access='read'/>"
    "    <method name='GetLayout'>"
    "      <arg name='parentId' type='i' direction='in'/>"
    "      <arg name='recursionDepth' type='i' direction='in'/>"
    "      <arg name='propertyNames' type='as' direction='in'/>"
    "      <arg name='revision' type='u' direction='out'/>"
    "      <arg name='layout' type='(ia{sv}av)' direction='out'/>"
    "    </method>"
    "    <method name='GetGroupProperties'>"
    "      <arg name='ids' type='ai' direction='in'/>"
    "      <arg name='propertyNames' type='as' direction='in'/>"
    "      <arg name='properties' type='a(ia{sv})' direction='out'/>"
    "    </method>"
    "    <method name='GetProperty'>"
    "      <arg name='id' type='i' direction='in'/>"
    "      <arg name='name' type='s' direction='in'/>"
    "      <arg name='value' type='v' direction='out'/>"
    "    </method>"
    "    <method name='Event'>"
    "      <arg name='id' type='i' direction='in'/>"
    "      <arg name='eventId' type='s' direction='in'/>"
    "      <arg name='data' type='v' direction='in'/>"
    "      <arg name='timestamp' type='u' direction='in'/>"
    "    </method>"
    "    <method name='EventGroup'>"
    "      <arg name='events' type='a(isvu)' direction='in'/>"
    "      <arg name='idErrors' type='ai' direction='out'/>"
    "    </method>"
    "    <method name='AboutToShow'>"
    "      <arg name='id' type='i' direction='in'/>"
    "      <arg name='needUpdate' type='b' direction='out'/>"
    "    </method>"
    "    <method name='AboutToShowGroup'>"
    "      <arg name='ids' type='ai' direction='in'/>"
    "      <arg name='updatesNeeded' type='ai' direction='out'/>"
    "      <arg name='idErrors' type='ai' direction='out'/>"
    "    </method>"
    "    <signal name='ItemsPropertiesUpdated'>"
    "      <arg name='updatedProps' type='a(ia{sv})'/>"
    "      <arg name='removedProps' type='a(ias)'/>"
    "    </signal>"
    "    <signal name='LayoutUpdated'>"
    "      <arg name='revision' type='u'/>"
    "      <arg name='parent' type='i'/>"
    "    </signal>"
    "  </interface>"
    "</node>";

typedef struct {
    GDBusConnection *conn;
    guint watcher_id;
    guint sni_reg_id;
    guint menu_reg_id;
    GDBusNodeInfo *sni_info;
    GDBusNodeInfo *menu_info;
    int watcher_present;
    int registered;
    guint32 menu_revision;

    char *icon_name;
    char *icon_theme_path;

    unsigned char *argb24;
    unsigned char *argb32;
    unsigned char *argb64;

    char *lbl_run;
    char *lbl_show;
    char *lbl_quit;

    TrayCallback cb;
    TrayLogCallback log_cb;
} TrayState;

static TrayState T = {0};

static void tray_log(const char *fmt, ...) {
    char buf[512];
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(buf, sizeof(buf), fmt, ap);
    va_end(ap);
    fprintf(stderr, "[Tray] %s\n", buf);
    if (T.log_cb) {
        T.log_cb(buf);
    }
}

static GVariant *build_empty_pixmap_array(void) {
    GVariantBuilder b;
    g_variant_builder_init(&b, G_VARIANT_TYPE("a(iiay)"));
    return g_variant_builder_end(&b);
}

static void add_pixmap(GVariantBuilder *b, int sz, const unsigned char *px) {
    if (!px || sz <= 0) return;
    gsize len = (gsize)sz * (gsize)sz * 4;
    GVariant *bytes = g_variant_new_fixed_array(G_VARIANT_TYPE_BYTE, px, len, 1);
    g_variant_builder_add(b, "(ii@ay)", sz, sz, bytes);
}

static GVariant *build_icon_pixmap_variant(void) {
    GVariantBuilder b;
    g_variant_builder_init(&b, G_VARIANT_TYPE("a(iiay)"));
    add_pixmap(&b, 24, T.argb24);
    add_pixmap(&b, 32, T.argb32);
    add_pixmap(&b, 64, T.argb64);
    return g_variant_builder_end(&b);
}

static GVariant *build_item_props_dict(int id) {
    GVariantBuilder props;
    g_variant_builder_init(&props, G_VARIANT_TYPE("a{sv}"));
    if (id == 0) {
        g_variant_builder_add(&props, "{sv}", "children-display", g_variant_new_string("submenu"));
    } else if (id == TRAY_ACTION_RUN) {
        g_variant_builder_add(&props, "{sv}", "label", g_variant_new_string(T.lbl_run ? T.lbl_run : "Run Arknights"));
        g_variant_builder_add(&props, "{sv}", "enabled", g_variant_new_boolean(TRUE));
        g_variant_builder_add(&props, "{sv}", "visible", g_variant_new_boolean(TRUE));
    } else if (id == TRAY_ACTION_SHOW) {
        g_variant_builder_add(&props, "{sv}", "label", g_variant_new_string(T.lbl_show ? T.lbl_show : "Show Launcher"));
        g_variant_builder_add(&props, "{sv}", "enabled", g_variant_new_boolean(TRUE));
        g_variant_builder_add(&props, "{sv}", "visible", g_variant_new_boolean(TRUE));
    } else if (id == 3) {
        g_variant_builder_add(&props, "{sv}", "type", g_variant_new_string("separator"));
        g_variant_builder_add(&props, "{sv}", "visible", g_variant_new_boolean(TRUE));
    } else if (id == TRAY_ACTION_QUIT) {
        g_variant_builder_add(&props, "{sv}", "label", g_variant_new_string(T.lbl_quit ? T.lbl_quit : "Quit"));
        g_variant_builder_add(&props, "{sv}", "enabled", g_variant_new_boolean(TRUE));
        g_variant_builder_add(&props, "{sv}", "visible", g_variant_new_boolean(TRUE));
    }
    return g_variant_builder_end(&props);
}

static GVariant *build_leaf_node(int id) {
    GVariantBuilder empty_children;
    g_variant_builder_init(&empty_children, G_VARIANT_TYPE("av"));
    return g_variant_new("(i@a{sv}@av)", id, build_item_props_dict(id), g_variant_builder_end(&empty_children));
}

static GVariant *build_root_layout(void) {
    GVariantBuilder children;
    g_variant_builder_init(&children, G_VARIANT_TYPE("av"));
    g_variant_builder_add(&children, "v", build_leaf_node(TRAY_ACTION_RUN));
    g_variant_builder_add(&children, "v", build_leaf_node(TRAY_ACTION_SHOW));
    g_variant_builder_add(&children, "v", build_leaf_node(3));
    g_variant_builder_add(&children, "v", build_leaf_node(TRAY_ACTION_QUIT));
    return g_variant_new("(i@a{sv}@av)", 0, build_item_props_dict(0), g_variant_builder_end(&children));
}

// === StatusNotifierItem Handlers ===
static void sni_handle_method(
    GDBusConnection *conn, const gchar *sender, const gchar *obj_path,
    const gchar *iface_name, const gchar *method_name, GVariant *params,
    GDBusMethodInvocation *inv, gpointer user_data
) {
    (void)conn; (void)sender; (void)obj_path; (void)iface_name; (void)params; (void)user_data;
    if (g_strcmp0(method_name, "Activate") == 0 || g_strcmp0(method_name, "SecondaryActivate") == 0) {
        if (T.cb) T.cb(TRAY_ACTION_ACTIVATE);
    }
    g_dbus_method_invocation_return_value(inv, NULL);
}

static GVariant *sni_get_property(
    GDBusConnection *conn, const gchar *sender, const gchar *obj_path,
    const gchar *iface_name, const gchar *prop_name, GError **error, gpointer user_data
) {
    (void)conn; (void)sender; (void)obj_path; (void)iface_name; (void)error; (void)user_data;
    if (g_strcmp0(prop_name, "Category") == 0) return g_variant_new_string("ApplicationStatus");
    if (g_strcmp0(prop_name, "Id") == 0) return g_variant_new_string("arknights-linux-launcher");
    if (g_strcmp0(prop_name, "Title") == 0) return g_variant_new_string("Archknights");
    if (g_strcmp0(prop_name, "Status") == 0) return g_variant_new_string("Active");
    if (g_strcmp0(prop_name, "WindowId") == 0) return g_variant_new_int32(0);
    if (g_strcmp0(prop_name, "IconThemePath") == 0) return g_variant_new_string(T.icon_theme_path ? T.icon_theme_path : "");
    if (g_strcmp0(prop_name, "IconName") == 0) return g_variant_new_string(T.icon_name ? T.icon_name : "");
    if (g_strcmp0(prop_name, "IconPixmap") == 0) return build_icon_pixmap_variant();
    if (g_strcmp0(prop_name, "OverlayIconName") == 0) return g_variant_new_string("");
    if (g_strcmp0(prop_name, "OverlayIconPixmap") == 0) return build_empty_pixmap_array();
    if (g_strcmp0(prop_name, "AttentionIconName") == 0) return g_variant_new_string("");
    if (g_strcmp0(prop_name, "AttentionIconPixmap") == 0) return build_empty_pixmap_array();
    if (g_strcmp0(prop_name, "AttentionMovieName") == 0) return g_variant_new_string("");
    if (g_strcmp0(prop_name, "ItemIsMenu") == 0) return g_variant_new_boolean(FALSE);
    if (g_strcmp0(prop_name, "Menu") == 0) return g_variant_new_object_path("/MenuBar");
    if (g_strcmp0(prop_name, "ToolTip") == 0) {
        return g_variant_new("(s@a(iiay)ss)", T.icon_name ? T.icon_name : "", build_empty_pixmap_array(),
                             "Archknights", "Click: Show/Hide · Right-click: Run / Show / Quit");
    }
    return NULL;
}

static const GDBusInterfaceVTable SNI_VTABLE = {
    sni_handle_method,
    sni_get_property,
    NULL,
    {0}
};

// === com.canonical.dbusmenu Handlers ===
static void menu_handle_method(
    GDBusConnection *conn, const gchar *sender, const gchar *obj_path,
    const gchar *iface_name, const gchar *method_name, GVariant *params,
    GDBusMethodInvocation *inv, gpointer user_data
) {
    (void)conn; (void)sender; (void)obj_path; (void)iface_name; (void)user_data;

    if (g_strcmp0(method_name, "GetLayout") == 0) {
        gint32 parent_id = 0;
        g_variant_get_child(params, 0, "i", &parent_id);
        GVariant *layout = (parent_id == 0) ? build_root_layout() : build_leaf_node(parent_id);
        g_dbus_method_invocation_return_value(inv, g_variant_new("(u@(ia{sv}av))", T.menu_revision, layout));
        return;
    }

    if (g_strcmp0(method_name, "GetGroupProperties") == 0) {
        GVariantIter *iter = NULL;
        g_variant_get_child(params, 0, "ai", &iter);
        GVariantBuilder res;
        g_variant_builder_init(&res, G_VARIANT_TYPE("a(ia{sv})"));
        gint32 id = 0;
        if (iter) {
            while (g_variant_iter_next(iter, "i", &id)) {
                g_variant_builder_add(&res, "(i@a{sv})", id, build_item_props_dict(id));
            }
            g_variant_iter_free(iter);
        }
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@a(ia{sv}))", g_variant_builder_end(&res)));
        return;
    }

    if (g_strcmp0(method_name, "GetProperty") == 0) {
        gint32 id = 0;
        const gchar *name = NULL;
        g_variant_get(params, "(i&s)", &id, &name);
        GVariant *dict = build_item_props_dict(id);
        GVariant *val = g_variant_lookup_value(dict, name, NULL);
        g_variant_unref(dict);
        if (!val) val = g_variant_new_string("");
        g_dbus_method_invocation_return_value(inv, g_variant_new("(v)", val));
        return;
    }

    if (g_strcmp0(method_name, "Event") == 0) {
        gint32 id = 0;
        const gchar *event_id = NULL;
        GVariant *ev_data = NULL;
        guint32 ts = 0;
        g_variant_get(params, "(i&svu)", &id, &event_id, &ev_data, &ts);
        if (ev_data) g_variant_unref(ev_data);
        if (g_strcmp0(event_id, "clicked") == 0 && T.cb) {
            T.cb(id);
        }
        g_dbus_method_invocation_return_value(inv, NULL);
        return;
    }

    if (g_strcmp0(method_name, "EventGroup") == 0) {
        GVariantIter *iter = NULL;
        g_variant_get_child(params, 0, "a(isvu)", &iter);
        gint32 id = 0;
        const gchar *event_id = NULL;
        GVariant *ev_data = NULL;
        guint32 ts = 0;
        if (iter) {
            while (g_variant_iter_next(iter, "(i&svu)", &id, &event_id, &ev_data, &ts)) {
                if (ev_data) g_variant_unref(ev_data);
                if (g_strcmp0(event_id, "clicked") == 0 && T.cb) {
                    T.cb(id);
                }
            }
            g_variant_iter_free(iter);
        }
        GVariantBuilder errs;
        g_variant_builder_init(&errs, G_VARIANT_TYPE("ai"));
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@ai)", g_variant_builder_end(&errs)));
        return;
    }

    if (g_strcmp0(method_name, "AboutToShow") == 0) {
        g_dbus_method_invocation_return_value(inv, g_variant_new("(b)", FALSE));
        return;
    }

    if (g_strcmp0(method_name, "AboutToShowGroup") == 0) {
        GVariantBuilder a, b;
        g_variant_builder_init(&a, G_VARIANT_TYPE("ai"));
        g_variant_builder_init(&b, G_VARIANT_TYPE("ai"));
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@ai@ai)", g_variant_builder_end(&a), g_variant_builder_end(&b)));
        return;
    }

    g_dbus_method_invocation_return_value(inv, NULL);
}

static GVariant *menu_get_property(
    GDBusConnection *conn, const gchar *sender, const gchar *obj_path,
    const gchar *iface_name, const gchar *prop_name, GError **error, gpointer user_data
) {
    (void)conn; (void)sender; (void)obj_path; (void)iface_name; (void)error; (void)user_data;
    if (g_strcmp0(prop_name, "Version") == 0) return g_variant_new_uint32(3);
    if (g_strcmp0(prop_name, "TextDirection") == 0) return g_variant_new_string("ltr");
    if (g_strcmp0(prop_name, "Status") == 0) return g_variant_new_string("normal");
    if (g_strcmp0(prop_name, "IconThemePath") == 0) {
        GVariantBuilder b;
        g_variant_builder_init(&b, G_VARIANT_TYPE("as"));
        if (T.icon_theme_path && T.icon_theme_path[0]) {
            g_variant_builder_add(&b, "s", T.icon_theme_path);
        }
        return g_variant_builder_end(&b);
    }
    return NULL;
}

static const GDBusInterfaceVTable MENU_VTABLE = {
    menu_handle_method,
    menu_get_property,
    NULL,
    {0}
};

static void on_register_done(GObject *src, GAsyncResult *res, gpointer u) {
    (void)u;
    GError *err = NULL;
    GVariant *ret = g_dbus_connection_call_finish(G_DBUS_CONNECTION(src), res, &err);
    if (err) {
        tray_log("RegisterStatusNotifierItem failed: %s", err->message);
        g_error_free(err);
        T.registered = 0;
        return;
    }
    if (ret) g_variant_unref(ret);
    T.registered = 1;
    tray_log("Registered /StatusNotifierItem with StatusNotifierWatcher (bus %s)",
             g_dbus_connection_get_unique_name(T.conn));
    if (T.conn) {
        if (T.icon_theme_path && T.icon_theme_path[0]) {
            g_dbus_connection_emit_signal(
                T.conn, NULL, "/StatusNotifierItem", "org.kde.StatusNotifierItem",
                "NewIconThemePath", g_variant_new("(s)", T.icon_theme_path), NULL
            );
        }
        g_dbus_connection_emit_signal(T.conn, NULL, "/StatusNotifierItem", "org.kde.StatusNotifierItem", "NewIcon", NULL, NULL);
        g_dbus_connection_emit_signal(T.conn, NULL, "/StatusNotifierItem", "org.kde.StatusNotifierItem", "NewStatus", g_variant_new("(s)", "Active"), NULL);
    }
}

static void register_with_watcher(void) {
    if (!T.conn || !T.sni_reg_id || !T.watcher_present) return;
    // Pass "/StatusNotifierItem" object path directly (matches ksni / libayatana-appindicator3 / Waybar!)
    g_dbus_connection_call(
        T.conn,
        "org.kde.StatusNotifierWatcher",
        "/StatusNotifierWatcher",
        "org.kde.StatusNotifierWatcher",
        "RegisterStatusNotifierItem",
        g_variant_new("(s)", "/StatusNotifierItem"),
        NULL,
        G_DBUS_CALL_FLAGS_NONE,
        5000,
        NULL,
        on_register_done,
        NULL
    );
}

static void on_watcher_appeared(GDBusConnection *conn, const gchar *name, const gchar *owner, gpointer u) {
    (void)conn; (void)name; (void)u;
    tray_log("StatusNotifierWatcher detected (owner %s)", owner ? owner : "unknown");
    T.watcher_present = 1;
    register_with_watcher();
}

static void on_watcher_vanished(GDBusConnection *conn, const gchar *name, gpointer u) {
    (void)conn; (void)name; (void)u;
    tray_log("StatusNotifierWatcher vanished");
    T.watcher_present = 0;
    T.registered = 0;
}

void tray_init(
    const char *icon_name,
    const char *icon_theme_path,
    const unsigned char *argb24,
    const unsigned char *argb32,
    const unsigned char *argb64,
    TrayCallback cb,
    TrayLogCallback log_cb
) {
    T.cb = cb;
    T.log_cb = log_cb;
    T.menu_revision = 1;
    T.lbl_run = g_strdup("Run Arknights");
    T.lbl_show = g_strdup("Show Launcher");
    T.lbl_quit = g_strdup("Quit");
    T.icon_name = (icon_name && icon_name[0]) ? g_strdup(icon_name) : NULL;
    T.icon_theme_path = (icon_theme_path && icon_theme_path[0]) ? g_strdup(icon_theme_path) : NULL;

    tray_log("Tray icon configured (name=%s, theme_path=%s)",
             T.icon_name ? T.icon_name : "<pixmap-only>",
             T.icon_theme_path ? T.icon_theme_path : "");

    if (argb24) T.argb24 = g_memdup2(argb24, 24 * 24 * 4);
    if (argb32) T.argb32 = g_memdup2(argb32, 32 * 32 * 4);
    if (argb64) T.argb64 = g_memdup2(argb64, 64 * 64 * 4);

    GError *err = NULL;
    T.conn = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, &err);
    if (!T.conn) {
        tray_log("Failed connecting to session D-Bus: %s", err ? err->message : "unknown");
        g_clear_error(&err);
        return;
    }

    T.sni_info = g_dbus_node_info_new_for_xml(SNI_INTROSPECTION_XML, &err);
    if (err) {
        tray_log("SNI XML error: %s", err->message);
        g_clear_error(&err);
    }
    T.menu_info = g_dbus_node_info_new_for_xml(DBUSMENU_INTROSPECTION_XML, &err);
    if (err) {
        tray_log("Menu XML error: %s", err->message);
        g_clear_error(&err);
    }

    if (T.sni_info && T.sni_info->interfaces[0]) {
        T.sni_reg_id = g_dbus_connection_register_object(
            T.conn, "/StatusNotifierItem", T.sni_info->interfaces[0], &SNI_VTABLE, NULL, NULL, &err
        );
        if (err) {
            tray_log("Failed registering /StatusNotifierItem: %s", err->message);
            g_clear_error(&err);
        }
    }
    if (T.menu_info && T.menu_info->interfaces[0]) {
        T.menu_reg_id = g_dbus_connection_register_object(
            T.conn, "/MenuBar", T.menu_info->interfaces[0], &MENU_VTABLE, NULL, NULL, &err
        );
        if (err) {
            tray_log("Failed registering /MenuBar: %s", err->message);
            g_clear_error(&err);
        }
    }

    T.watcher_id = g_bus_watch_name_on_connection(
        T.conn,
        "org.kde.StatusNotifierWatcher",
        G_BUS_NAME_WATCHER_FLAGS_NONE,
        on_watcher_appeared,
        on_watcher_vanished,
        NULL,
        NULL
    );
}

typedef struct {
    char *run_lbl;
    char *show_lbl;
    char *quit_lbl;
} TrayLabelUpdate;

static gboolean apply_tray_labels_idle(gpointer data) {
    TrayLabelUpdate *u = (TrayLabelUpdate *)data;
    g_free(T.lbl_run);
    g_free(T.lbl_show);
    g_free(T.lbl_quit);
    T.lbl_run = u->run_lbl;
    T.lbl_show = u->show_lbl;
    T.lbl_quit = u->quit_lbl;
    g_free(u);

    T.menu_revision++;
    if (T.conn) {
        g_dbus_connection_emit_signal(
            T.conn,
            NULL,
            "/MenuBar",
            "com.canonical.dbusmenu",
            "LayoutUpdated",
            g_variant_new("(ui)", T.menu_revision, 0),
            NULL
        );
    }
    return G_SOURCE_REMOVE;
}

void tray_update_labels(const char *run_label, const char *show_label, const char *quit_label) {
    TrayLabelUpdate *u = g_new0(TrayLabelUpdate, 1);
    u->run_lbl = g_strdup(run_label ? run_label : "Run Arknights");
    u->show_lbl = g_strdup(show_label ? show_label : "Show Launcher");
    u->quit_lbl = g_strdup(quit_label ? quit_label : "Quit");
    g_idle_add(apply_tray_labels_idle, u);
}

int tray_is_active(void) {
    return (T.watcher_present && T.registered) ? 1 : 0;
}

void tray_shutdown(void) {
    if (T.watcher_id) {
        g_bus_unwatch_name(T.watcher_id);
        T.watcher_id = 0;
    }
    if (T.conn) {
        if (T.sni_reg_id) g_dbus_connection_unregister_object(T.conn, T.sni_reg_id);
        if (T.menu_reg_id) g_dbus_connection_unregister_object(T.conn, T.menu_reg_id);
        T.sni_reg_id = 0;
        T.menu_reg_id = 0;
        g_object_unref(T.conn);
        T.conn = NULL;
    }
    if (T.sni_info) { g_dbus_node_info_unref(T.sni_info); T.sni_info = NULL; }
    if (T.menu_info) { g_dbus_node_info_unref(T.menu_info); T.menu_info = NULL; }
    g_free(T.icon_name); T.icon_name = NULL;
    g_free(T.icon_theme_path); T.icon_theme_path = NULL;
    g_free(T.argb24); T.argb24 = NULL;
    g_free(T.argb32); T.argb32 = NULL;
    g_free(T.argb64); T.argb64 = NULL;
    g_free(T.lbl_run); T.lbl_run = NULL;
    g_free(T.lbl_show); T.lbl_show = NULL;
    g_free(T.lbl_quit); T.lbl_quit = NULL;
    T.watcher_present = 0;
    T.registered = 0;
}
