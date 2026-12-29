#include "ui.h"
#include "tray.h"
#include <gtk/gtk.h>
#include <math.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    GtkApplication *app;
    GtkWidget *window;
    GtkWidget *bg_picture;

    // Top bar
    GtkWidget *client_icon_pic;
    GtkWidget *subtitle_lbl;
    GtkWidget *status_dot;
    GtkWidget *status_lbl;
    GtkWidget *btn_lang;
    GtkWidget *lang_popover;
    GtkWidget *btn_console;
    GtkWidget *btn_settings;

    // Top-center floating toast / notice revealer
    GtkWidget *toast_revealer;
    GtkWidget *toast_box;
    GtkWidget *toast_tag;
    GtkWidget *toast_lbl;
    GtkWidget *toast_action_btn;
    char *last_toast_text;

    // Right-edge floating social rail
    GtkWidget *social_rail;

    // Bottom-left media dock (Banner Stack + News)
    GtkWidget *banner_stack;
    GtkWidget *banner_pic_a;
    GtkWidget *banner_pic_b;
    int banner_active_slot;
    GdkTexture *banner_cache[16];
    gint banner_cached[16];
    GtkWidget *banner_placeholder;
    GtkWidget *banner_counter_lbl;
    char *banner_jump_url;

    GtkWidget *news_tabs_box;
    GtkWidget *news_list_box;
    GtkWidget *official_site_btn;

    // Bottom-right launch dock
    GtkWidget *meta_version_lbl;
    GtkWidget *meta_runner_lbl;
    GtkWidget *runner_warn_revealer;
    GtkWidget *runner_warn_lbl;

    // Inline custom download path selector
    GtkWidget *path_dir_lbl;
    GtkWidget *path_disk_lbl;
    GtkWidget *btn_change_dir;

    // Animated Launch <-> Progress Stack
    GtkWidget *action_stack;
    GtkWidget *btn_primary;
    GtkWidget *btn_more;
    GtkWidget *more_popover;
    GtkWidget *menu_refresh;
    GtkWidget *menu_repair;
    GtkWidget *menu_open_dir;
    GtkWidget *menu_uninstall;

    // Smooth 60fps progress bar
    GtkWidget *progress_msg_lbl;
    GtkWidget *progress_pct_lbl;
    GtkWidget *progress_bar;
    GtkWidget *progress_meta_lbl;
    GtkWidget *progress_file_lbl;
    GtkWidget *btn_pause;
    double prog_target;
    double prog_current;
    guint prog_tick_id;

    // Console, Settings & Language Picker windows
    GtkWidget *console_win;
    GtkWidget *console_view;
    gint console_open;
    int console_tab;
    GtkWidget *settings_win;
    GtkWidget *lang_picker_win;
    int lang_picker_chosen;
    int quitting;
    int app_held;
    gint window_visible;
} AppWidgets;

typedef struct {
    char *lang_badge;
    char *console_btn;
    char *settings_btn;
    char *change_folder_btn;
    char *pause_btn;
    char *check_updates;
    char *verify_repair;
    char *open_game_folder;
    char *uninstall_game;
    char *runner_warn;
    char *no_news;
    char *logs_hint;
    char *save_log_btn;
    char *open_logs_dir_btn;
    char *uninstall_title;
    char *uninstall_detail;
    char *cancel_btn;
    char *save_btn;
    char *settings_title;
    char *game_dir_label;
    char *runner_label;
    char *custom_runner_label;
    char *prefix_label;
    char *window_mode_label;
    char *win_mode_direct;
    char *win_mode_virt;
    char *virt_res_label;
    char *toggle_wayland_title;
    char *toggle_wayland_sub;
    char *toggle_perf_title;
    char *toggle_perf_sub;
    char *toggle_gamemode_sub;
    char *toggle_mangohud_sub;
    char *toggle_exp_title;
    char *toggle_exp_sub;
    char *parallel_label;
    char *proxy_label;
    char *extra_env_label;
    char *pick_folder_title;
    char *save_log_title;
} UiLangCache;

static AppWidgets G = {0};
static UiLangCache L = {0};

static const char *lang_or(const char *val, const char *fallback) {
    return (val && val[0]) ? val : fallback;
}

static void free_lang_cache(UiLangCache *c) {
    if (!c) return;
    g_free(c->lang_badge);
    g_free(c->console_btn);
    g_free(c->settings_btn);
    g_free(c->change_folder_btn);
    g_free(c->pause_btn);
    g_free(c->check_updates);
    g_free(c->verify_repair);
    g_free(c->open_game_folder);
    g_free(c->uninstall_game);
    g_free(c->runner_warn);
    g_free(c->no_news);
    g_free(c->logs_hint);
    g_free(c->save_log_btn);
    g_free(c->open_logs_dir_btn);
    g_free(c->uninstall_title);
    g_free(c->uninstall_detail);
    g_free(c->cancel_btn);
    g_free(c->save_btn);
    g_free(c->settings_title);
    g_free(c->game_dir_label);
    g_free(c->runner_label);
    g_free(c->custom_runner_label);
    g_free(c->prefix_label);
    g_free(c->window_mode_label);
    g_free(c->win_mode_direct);
    g_free(c->win_mode_virt);
    g_free(c->virt_res_label);
    g_free(c->toggle_wayland_title);
    g_free(c->toggle_wayland_sub);
    g_free(c->toggle_perf_title);
    g_free(c->toggle_perf_sub);
    g_free(c->toggle_gamemode_sub);
    g_free(c->toggle_mangohud_sub);
    g_free(c->toggle_exp_title);
    g_free(c->toggle_exp_sub);
    g_free(c->parallel_label);
    g_free(c->proxy_label);
    g_free(c->extra_env_label);
    g_free(c->pick_folder_title);
    g_free(c->save_log_title);
    memset(c, 0, sizeof(*c));
}

static const char *APP_CSS =
    "window.main-win {"
    "  background-color: #090c11;"
    "  color: #f1f5f9;"
    "}"
    ".hero-canvas {"
    "  background: radial-gradient(circle at 72% 28%, rgba(0,184,240,0.16), transparent 52%),"
    "              radial-gradient(circle at 18% 82%, rgba(245,184,0,0.10), transparent 48%),"
    "              linear-gradient(155deg, #0d121a 0%, #090c11 55%, #07090d 100%);"
    "}"
    ".cinematic-vignette {"
    "  background: linear-gradient(180deg, rgba(8,11,16,0.72) 0%, rgba(8,11,16,0.12) 28%, rgba(8,11,16,0.22) 55%, rgba(8,11,16,0.88) 100%);"
    "}"
    /* Top Floating Header */
    ".top-header { padding: 16px 24px 10px 24px; }"
    ".client-icon-frame { border-radius: 7px; border: 1px solid rgba(0,184,240,0.55); background: #0d131d; box-shadow: 0 2px 10px rgba(0,0,0,0.40); }"
    ".wordmark { font-size: 17px; font-weight: 900; letter-spacing: 3.5px; color: #ffffff; }"
    ".wordmark-accent { color: #00b8f0; font-size: 11px; font-weight: 800; letter-spacing: 1.5px; background: rgba(0,184,240,0.14); border: 1px solid rgba(0,184,240,0.40); border-radius: 3px; padding: 1px 6px; }"
    ".wordmark-sub { font-size: 11px; color: rgba(226,232,240,0.65); letter-spacing: 0.6px; }"
    ".status-dot { min-width: 7px; min-height: 7px; border-radius: 999px; background: #64748b; }"
    ".status-dot.online { background: #22c55e; box-shadow: 0 0 8px rgba(34,197,94,0.8); }"
    ".status-dot.offline { background: #ef4444; box-shadow: 0 0 8px rgba(239,68,68,0.8); }"
    ".status-txt { font-size: 11.5px; color: rgba(226,232,240,0.78); }"
    "button.hdr-btn, menubutton.hdr-btn > button {"
    "  background: rgba(15,20,28,0.62);"
    "  color: rgba(241,245,249,0.88);"
    "  border: 1px solid rgba(255,255,255,0.12);"
    "  border-radius: 4px;"
    "  padding: 6px 12px;"
    "  font-size: 11.5px;"
    "  font-weight: 600;"
    "  transition: background 180ms ease, border-color 180ms ease, color 180ms ease;"
    "}"
    "button.hdr-btn:hover, menubutton.hdr-btn > button:hover {"
    "  background: rgba(0,184,240,0.18);"
    "  border-color: rgba(0,184,240,0.65);"
    "  color: #ffffff;"
    "}"
    /* Floating Toast */
    ".toast-bar {"
    "  background: rgba(15,19,27,0.92);"
    "  border: 1px solid rgba(245,184,0,0.55);"
    "  border-radius: 4px;"
    "  padding: 8px 14px;"
    "  box-shadow: 0 10px 28px rgba(0,0,0,0.45);"
    "}"
    ".toast-bar.err { border-color: rgba(239,68,68,0.7); }"
    ".toast-bar.update { border-color: rgba(0,184,240,0.75); }"
    ".toast-tag { background: #f5b800; color: #0b0e14; font-size: 10px; font-weight: 900; letter-spacing: 0.8px; border-radius: 2px; padding: 2px 6px; }"
    ".toast-bar.err .toast-tag { background: #ef4444; color: #ffffff; }"
    ".toast-bar.update .toast-tag { background: #00b8f0; color: #090c11; }"
    ".toast-lbl { font-size: 12px; color: #f1f5f9; }"
    "button.toast-action-btn {"
    "  background: #00b8f0;"
    "  color: #090c11;"
    "  border: none;"
    "  border-radius: 3px;"
    "  padding: 4px 10px;"
    "  font-size: 11px;"
    "  font-weight: 800;"
    "  transition: background 150ms ease;"
    "}"
    "button.toast-action-btn:hover { background: #38bdf8; }"
    /* Social Rail */
    ".social-rail {"
    "  background: rgba(12,16,23,0.64);"
    "  border: 1px solid rgba(255,255,255,0.09);"
    "  border-radius: 4px;"
    "  padding: 6px;"
    "}"
    "button.social-btn {"
    "  background: transparent;"
    "  color: rgba(226,232,240,0.78);"
    "  border: 1px solid transparent;"
    "  border-radius: 3px;"
    "  padding: 5px 8px;"
    "  font-size: 11px;"
    "  font-weight: 700;"
    "  transition: background 160ms ease, color 160ms ease, border-color 160ms ease;"
    "}"
    "button.social-btn:hover {"
    "  background: rgba(0,184,240,0.16);"
    "  border-color: rgba(0,184,240,0.45);"
    "  color: #38bdf8;"
    "}"
    /* Bottom-Left Media Dock */
    ".media-dock {"
    "  background: rgba(12,16,23,0.76);"
    "  border: 1px solid rgba(255,255,255,0.11);"
    "  border-radius: 4px;"
    "  padding: 10px;"
    "  box-shadow: 0 16px 36px rgba(0,0,0,0.45);"
    "}"
    ".banner-box {"
    "  background: #0d131d;"
    "  border: 1px solid rgba(255,255,255,0.08);"
    "  border-radius: 3px;"
    "  min-height: 175px;"
    "}"
    "button.banner-arrow {"
    "  background: rgba(9,12,17,0.68);"
    "  color: #ffffff;"
    "  border: 1px solid rgba(255,255,255,0.18);"
    "  border-radius: 3px;"
    "  min-width: 26px;"
    "  min-height: 26px;"
    "  padding: 0;"
    "  font-weight: 800;"
    "  transition: background 160ms ease, border-color 160ms ease;"
    "}"
    "button.banner-arrow:hover { background: rgba(0,184,240,0.75); border-color: #00b8f0; }"
    ".banner-counter { background: rgba(9,12,17,0.75); color: rgba(241,245,249,0.9); border-radius: 2px; padding: 2px 7px; font-size: 10.5px; font-weight: 700; }"
    "button.news-tab {"
    "  background: transparent;"
    "  color: rgba(148,163,184,0.88);"
    "  border: none;"
    "  border-bottom: 2px solid transparent;"
    "  border-radius: 0;"
    "  padding: 4px 8px;"
    "  font-size: 11.5px;"
    "  font-weight: 700;"
    "  transition: color 160ms ease, border-color 160ms ease;"
    "}"
    "button.news-tab:hover { color: #ffffff; }"
    "button.news-tab.active { color: #00b8f0; border-bottom-color: #00b8f0; }"
    "button.news-row {"
    "  background: transparent;"
    "  border: none;"
    "  border-radius: 3px;"
    "  padding: 5px 6px;"
    "  color: rgba(241,245,249,0.88);"
    "  font-size: 12px;"
    "  transition: background 150ms ease, color 150ms ease;"
    "}"
    "button.news-row:hover { background: rgba(255,255,255,0.08); color: #ffffff; }"
    ".news-date { font-size: 11px; color: rgba(148,163,184,0.75); }"
    /* Bottom-Right Launch Dock */
    ".launch-dock {"
    "  min-width: 440px;"
    "}"
    ".meta-strip { font-size: 11.5px; color: rgba(226,232,240,0.78); }"
    ".meta-runner { font-size: 11.5px; color: #38bdf8; font-weight: 600; }"
    ".runner-warn {"
    "  background: rgba(245,184,0,0.14);"
    "  border-left: 3px solid #f5b800;"
    "  border-radius: 3px;"
    "  padding: 7px 10px;"
    "  font-size: 11.5px;"
    "  color: #fde68a;"
    "}"
    /* Inline Custom Download Path Bar */
    ".path-bar {"
    "  background: rgba(12,16,23,0.78);"
    "  border: 1px solid rgba(255,255,255,0.12);"
    "  border-radius: 4px;"
    "  padding: 8px 10px;"
    "  transition: border-color 180ms ease;"
    "}"
    ".path-bar:hover { border-color: rgba(0,184,240,0.48); }"
    ".path-dir { font-family: monospace; font-size: 11.5px; color: #e2e8f0; }"
    ".path-disk { font-size: 11px; color: #00b8f0; font-weight: 600; }"
    "button.path-btn {"
    "  background: rgba(255,255,255,0.08);"
    "  color: #f1f5f9;"
    "  border: 1px solid rgba(255,255,255,0.14);"
    "  border-radius: 3px;"
    "  padding: 4px 10px;"
    "  font-size: 11px;"
    "  font-weight: 700;"
    "  transition: background 160ms ease, border-color 160ms ease;"
    "}"
    "button.path-btn:hover { background: rgba(0,184,240,0.22); border-color: #00b8f0; }"
    /* Primary Rhodes Action Button */
    "button.cta-hero {"
    "  background: linear-gradient(135deg, #f5b800 0%, #eab308 100%);"
    "  color: #090c11;"
    "  border: none;"
    "  border-radius: 4px;"
    "  min-height: 52px;"
    "  padding: 0 28px;"
    "  font-size: 15px;"
    "  font-weight: 900;"
    "  letter-spacing: 1.6px;"
    "  box-shadow: 0 8px 24px rgba(245,184,0,0.32);"
    "  transition: background 180ms ease, box-shadow 180ms ease, opacity 180ms ease;"
    "}"
    "button.cta-hero:hover {"
    "  background: linear-gradient(135deg, #facc15 0%, #f59e0b 100%);"
    "  box-shadow: 0 10px 30px rgba(245,184,0,0.48);"
    "}"
    "button.cta-hero:disabled { opacity: 0.48; box-shadow: none; }"
    "button.cta-hero.running {"
    "  background: linear-gradient(135deg, #ef4444 0%, #dc2626 100%);"
    "  color: #ffffff;"
    "  box-shadow: 0 8px 24px rgba(239,68,68,0.38);"
    "}"
    "menubutton.more-btn > button {"
    "  background: rgba(15,20,28,0.82);"
    "  color: #f1f5f9;"
    "  border: 1px solid rgba(255,255,255,0.16);"
    "  border-radius: 4px;"
    "  min-width: 52px;"
    "  min-height: 52px;"
    "  font-size: 18px;"
    "  font-weight: 800;"
    "  transition: background 160ms ease, border-color 160ms ease;"
    "}"
    "menubutton.more-btn > button:hover { background: rgba(0,184,240,0.18); border-color: #00b8f0; }"
    /* Popover Menu */
    "popover.dark-pop contents {"
    "  background: #10151e;"
    "  border: 1px solid rgba(255,255,255,0.14);"
    "  border-radius: 6px;"
    "  padding: 6px;"
    "}"
    "button.pop-item {"
    "  background: transparent;"
    "  color: #e2e8f0;"
    "  border: none;"
    "  border-radius: 4px;"
    "  padding: 8px 12px;"
    "  font-size: 12.5px;"
    "  font-weight: 600;"
    "  transition: background 140ms ease, color 140ms ease;"
    "}"
    "button.pop-item:hover { background: rgba(0,184,240,0.16); color: #ffffff; }"
    "button.pop-item.danger:hover { background: rgba(239,68,68,0.18); color: #fca5a5; }"
    /* Smooth Progress Card */
    ".progress-card {"
    "  background: rgba(12,16,23,0.86);"
    "  border: 1px solid rgba(0,184,240,0.42);"
    "  border-radius: 4px;"
    "  padding: 12px 14px;"
    "}"
    "progressbar trough { min-height: 7px; border-radius: 2px; background: rgba(255,255,255,0.12); }"
    "progressbar progress { min-height: 7px; border-radius: 2px; background: linear-gradient(90deg, #0284c7, #00b8f0, #67e8f9); }"
    ".prog-msg { font-size: 12.5px; font-weight: 700; color: #f8fafc; }"
    ".prog-pct { font-size: 13px; font-weight: 800; color: #00b8f0; }"
    ".prog-meta { font-size: 11px; color: #94a3b8; }"
    ".prog-file { font-family: monospace; font-size: 10.5px; color: #64748b; }"
    /* Dialogs */
    "window.dialog-win { background-color: #0f141d; color: #f1f5f9; }"
    ".console-view { background: #070a0f; color: #cbd5e1; font-family: monospace; font-size: 12px; }"
    ".field-lbl { font-size: 11.5px; color: #94a3b8; font-weight: 600; }"
    /* Clean Un-Stretched Settings Toggle Rows */
    ".toggle-group { background: rgba(255,255,255,0.03); border: 1px solid rgba(255,255,255,0.09); border-radius: 6px; padding: 4px 12px; }"
    ".toggle-row { padding: 8px 2px; border-bottom: 1px solid rgba(255,255,255,0.06); }"
    ".toggle-row:last-child { border-bottom: none; }"
    ".toggle-title { font-size: 12.5px; font-weight: 700; color: #f1f5f9; }"
    ".toggle-sub { font-size: 11px; color: #94a3b8; }"
    "switch.clean-sw { min-width: 44px; min-height: 24px; border-radius: 999px; background: rgba(148,163,184,0.28); border: 1px solid rgba(255,255,255,0.14); transition: background 150ms ease, border-color 150ms ease; }"
    "switch.clean-sw:checked { background: #00b8f0; border-color: #38bdf8; }"
    "switch.clean-sw > slider { min-width: 18px; min-height: 18px; margin: 2px; border-radius: 999px; background: #ffffff; box-shadow: 0 1px 3px rgba(0,0,0,0.45); }"
    /* First-Run Language Picker */
    "button.lang-picker-btn {"
    "  background: rgba(255,255,255,0.05);"
    "  color: #f1f5f9;"
    "  border: 1px solid rgba(255,255,255,0.12);"
    "  border-radius: 6px;"
    "  padding: 11px 16px;"
    "  font-size: 13.5px;"
    "  font-weight: 700;"
    "  transition: background 150ms ease, border-color 150ms ease, color 150ms ease;"
    "}"
    "button.lang-picker-btn:hover {"
    "  background: rgba(0,184,240,0.18);"
    "  border-color: #00b8f0;"
    "  color: #ffffff;"
    "}";

static char *dup_str(const char *s) {
    return s ? g_strdup(s) : g_strdup("");
}

static void clear_box(GtkWidget *box) {
    GtkWidget *c = gtk_widget_get_first_child(box);
    while (c) {
        GtkWidget *next = gtk_widget_get_next_sibling(c);
        gtk_box_remove(GTK_BOX(box), c);
        c = next;
    }
}

// 60fps smooth easing tick callback for GtkProgressBar
static gboolean progress_tick_cb(GtkWidget *widget, GdkFrameClock *clock, gpointer user_data) {
    (void)clock; (void)user_data;
    double diff = G.prog_target - G.prog_current;
    if (fabs(diff) < 0.002) {
        G.prog_current = G.prog_target;
        gtk_progress_bar_set_fraction(GTK_PROGRESS_BAR(widget), G.prog_current);
        G.prog_tick_id = 0;
        return G_SOURCE_REMOVE;
    }
    G.prog_current += diff * 0.18;
    gtk_progress_bar_set_fraction(GTK_PROGRESS_BAR(widget), G.prog_current);
    return G_SOURCE_CONTINUE;
}

static void animate_progress_to(double target) {
    if (target < 0.0) target = 0.0;
    if (target > 1.0) target = 1.0;
    G.prog_target = target;
    if (G.progress_bar && G.prog_tick_id == 0) {
        G.prog_tick_id = gtk_widget_add_tick_callback(G.progress_bar, progress_tick_cb, NULL, NULL);
    }
}

// === SIGNAL HANDLERS ===
static void on_primary_clicked(GtkButton *b, gpointer u) { (void)b; (void)u; goOnPrimaryClick(); }
static void on_pause_clicked(GtkButton *b, gpointer u) { (void)b; (void)u; goOnPauseClick(); }
static void on_lang_item_clicked(GtkButton *b, gpointer u) {
    (void)b;
    const char *code = (const char *)u;
    if (G.lang_popover) gtk_popover_popdown(GTK_POPOVER(G.lang_popover));
    if (code && code[0]) goOnSelectLanguage((char *)code);
}
static void on_toast_action_clicked(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    if (G.toast_revealer) gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), FALSE);
    goOnRestartToUpdate();
}
static void on_settings_clicked(GtkButton *b, gpointer u) { (void)b; (void)u; goOnOpenSettings(); }
static void on_banner_prev(GtkButton *b, gpointer u) { (void)b; (void)u; goOnBannerNav(-1); }
static void on_banner_next(GtkButton *b, gpointer u) { (void)b; (void)u; goOnBannerNav(1); }
static void on_toast_close(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    if (G.toast_revealer) gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), FALSE);
}

static void on_official_site_clicked(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    goOnOpenURL((char *)"https://www.arknights.global/");
}

static void on_banner_clicked(GtkGestureClick *g, int n, double x, double y, gpointer u) {
    (void)g; (void)n; (void)x; (void)y; (void)u;
    if (G.banner_jump_url && G.banner_jump_url[0]) {
        goOnOpenURL(G.banner_jump_url);
    }
}

static void free_closure_data(gpointer data, GClosure *closure) {
    (void)closure;
    g_free(data);
}

static void on_url_btn(GtkButton *b, gpointer u) {
    (void)b;
    char *url = (char *)u;
    if (url && url[0]) goOnOpenURL(url);
}

static void on_news_tab(GtkButton *b, gpointer u) {
    (void)b;
    goOnNewsTabSelect(GPOINTER_TO_INT(u));
}

// Inline Quick Custom Download Folder Picker
static void on_quick_folder_picked(GObject *src, GAsyncResult *res, gpointer user_data) {
    (void)user_data;
    GFile *file = gtk_file_dialog_select_folder_finish(GTK_FILE_DIALOG(src), res, NULL);
    if (file) {
        char *path = g_file_get_path(file);
        if (path) {
            goOnQuickChangeGameDir(path);
            g_free(path);
        }
        g_object_unref(file);
    }
}

static void on_change_dir_clicked(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    GtkFileDialog *fd = gtk_file_dialog_new();
    gtk_file_dialog_set_title(fd, lang_or(L.pick_folder_title, "Select Arknights Download / Install Folder"));
    gtk_file_dialog_select_folder(fd, GTK_WINDOW(G.window), NULL, on_quick_folder_picked, NULL);
    g_object_unref(fd);
}

// Popover Menu actions
static void on_menu_refresh(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    gtk_popover_popdown(GTK_POPOVER(G.more_popover));
    goOnRefreshClick();
}

static void on_menu_repair(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    gtk_popover_popdown(GTK_POPOVER(G.more_popover));
    goOnRepairClick();
}

static void on_menu_open_dir(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    gtk_popover_popdown(GTK_POPOVER(G.more_popover));
    goOnOpenGameFolder();
}

static void on_uninstall_resp(GObject *src, GAsyncResult *res, gpointer u) {
    (void)u;
    int choice = gtk_alert_dialog_choose_finish(GTK_ALERT_DIALOG(src), res, NULL);
    if (choice == 1) goOnUninstallConfirm();
}

static void on_menu_uninstall(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    gtk_popover_popdown(GTK_POPOVER(G.more_popover));
    GtkAlertDialog *dlg = gtk_alert_dialog_new("%s", lang_or(L.uninstall_title, "Uninstall Arknights EN?"));
    gtk_alert_dialog_set_detail(dlg, lang_or(L.uninstall_detail,
        "Remove all installed game files from the install folder? Launcher settings will be kept."));
    const char *btns[] = {lang_or(L.cancel_btn, "Cancel"), "Uninstall", NULL};
    gtk_alert_dialog_set_buttons(dlg, btns);
    gtk_alert_dialog_set_cancel_button(dlg, 0);
    gtk_alert_dialog_set_default_button(dlg, 0);
    gtk_alert_dialog_choose(dlg, GTK_WINDOW(G.window), NULL, on_uninstall_resp, NULL);
    g_object_unref(dlg);
}

// Console Window
static void on_console_tab_dl(GtkButton *b, gpointer u) { (void)b; (void)u; G.console_tab = 0; goOnOpenConsole(0); }
static void on_console_tab_run(GtkButton *b, gpointer u) { (void)b; (void)u; G.console_tab = 1; goOnOpenConsole(1); }
static void on_open_logs_folder(GtkButton *b, gpointer u) { (void)b; (void)u; goOnOpenLogsFolder(); }

static void on_save_log_picked(GObject *src, GAsyncResult *res, gpointer user_data) {
    (void)user_data;
    GFile *file = gtk_file_dialog_save_finish(GTK_FILE_DIALOG(src), res, NULL);
    if (file) {
        char *path = g_file_get_path(file);
        if (path) {
            goOnSaveLogToFile(path, G.console_tab);
            g_free(path);
        }
        g_object_unref(file);
    }
}

static void on_save_log_clicked(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    GtkFileDialog *fd = gtk_file_dialog_new();
    gtk_file_dialog_set_title(fd, lang_or(L.save_log_title, "Save Log As..."));
    gtk_file_dialog_set_initial_name(fd, G.console_tab == 1 ? "arknights-game.log" : "arknights-launcher.log");
    gtk_file_dialog_save(fd, GTK_WINDOW(G.console_win ? G.console_win : G.window), NULL, on_save_log_picked, NULL);
    g_object_unref(fd);
}

static gboolean on_console_close(GtkWindow *w, gpointer u) { (void)w; (void)u; G.console_win = NULL; G.console_view = NULL; g_atomic_int_set(&G.console_open, 0); return FALSE; }

static void on_console_clicked(GtkButton *b, gpointer u) {
    (void)b; (void)u;
    if (G.console_win) {
        gtk_window_present(GTK_WINDOW(G.console_win));
        goOnOpenConsole(G.console_tab);
        return;
    }
    GtkWidget *win = gtk_window_new();
    gtk_window_set_title(GTK_WINDOW(win), "Arknights Linux Client — Live Console");
    gtk_window_set_default_size(GTK_WINDOW(win), 800, 480);
    gtk_window_set_transient_for(GTK_WINDOW(win), GTK_WINDOW(G.window));
    gtk_widget_add_css_class(win, "dialog-win");
    g_signal_connect(win, "close-request", G_CALLBACK(on_console_close), NULL);

    GtkWidget *vb = gtk_box_new(GTK_ORIENTATION_VERTICAL, 10);
    gtk_widget_set_margin_top(vb, 14);
    gtk_widget_set_margin_bottom(vb, 14);
    gtk_widget_set_margin_start(vb, 14);
    gtk_widget_set_margin_end(vb, 14);

    GtkWidget *tabs = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    GtkWidget *t1 = gtk_button_new_with_label("Downloader Logs");
    GtkWidget *t2 = gtk_button_new_with_label("Game Runner Logs");
    gtk_widget_add_css_class(t1, "hdr-btn");
    gtk_widget_add_css_class(t2, "hdr-btn");
    g_signal_connect(t1, "clicked", G_CALLBACK(on_console_tab_dl), NULL);
    g_signal_connect(t2, "clicked", G_CALLBACK(on_console_tab_run), NULL);

    GtkWidget *sp = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_set_hexpand(sp, TRUE);

    GtkWidget *btn_save = gtk_button_new_with_label(lang_or(L.save_log_btn, "Save Log As..."));
    GtkWidget *btn_dir = gtk_button_new_with_label(lang_or(L.open_logs_dir_btn, "Open Logs Folder"));
    gtk_widget_add_css_class(btn_save, "hdr-btn");
    gtk_widget_add_css_class(btn_dir, "hdr-btn");
    g_signal_connect(btn_save, "clicked", G_CALLBACK(on_save_log_clicked), NULL);
    g_signal_connect(btn_dir, "clicked", G_CALLBACK(on_open_logs_folder), NULL);

    gtk_box_append(GTK_BOX(tabs), t1);
    gtk_box_append(GTK_BOX(tabs), t2);
    gtk_box_append(GTK_BOX(tabs), sp);
    gtk_box_append(GTK_BOX(tabs), btn_save);
    gtk_box_append(GTK_BOX(tabs), btn_dir);
    gtk_box_append(GTK_BOX(vb), tabs);

    GtkWidget *hint = gtk_label_new(lang_or(L.logs_hint,
        "Logs are auto-saved to: ~/.local/share/arknights-linux-launcher/logs/"));
    gtk_widget_add_css_class(hint, "field-lbl");
    gtk_widget_set_halign(hint, GTK_ALIGN_START);
    gtk_box_append(GTK_BOX(vb), hint);

    GtkWidget *sc = gtk_scrolled_window_new();
    gtk_widget_set_vexpand(sc, TRUE);
    GtkWidget *tv = gtk_text_view_new();
    gtk_text_view_set_editable(GTK_TEXT_VIEW(tv), FALSE);
    gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(tv), GTK_WRAP_WORD_CHAR);
    gtk_widget_add_css_class(tv, "console-view");
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(sc), tv);
    gtk_box_append(GTK_BOX(vb), sc);

    gtk_window_set_child(GTK_WINDOW(win), vb);
    G.console_win = win;
    G.console_view = tv;
    g_atomic_int_set(&G.console_open, 1);
    gtk_window_present(GTK_WINDOW(win));
    goOnOpenConsole(G.console_tab);
}

static gboolean on_main_window_close_request(GtkWindow *w, gpointer u) {
    (void)w; (void)u;
    if (!G.quitting && tray_is_active()) {
        gtk_widget_set_visible(G.window, FALSE);
        g_atomic_int_set(&G.window_visible, 0);
        return TRUE; // Minimize to Waybar tray instead of shutting down
    }
    g_atomic_int_set(&G.window_visible, 0);
    if (G.app_held && G.app) {
        G.app_held = 0;
        g_application_release(G_APPLICATION(G.app));
    }
    return FALSE;
}

static void on_tray_action(int action_id) {
    if (action_id == TRAY_ACTION_ACTIVATE) {
        if (G.window) {
            if (gtk_widget_get_visible(G.window)) {
                gtk_widget_set_visible(G.window, FALSE);
                g_atomic_int_set(&G.window_visible, 0);
            } else {
                gtk_widget_set_visible(G.window, TRUE);
                g_atomic_int_set(&G.window_visible, 1);
                gtk_window_present(GTK_WINDOW(G.window));
                goOnWindowShown();
            }
        }
    } else if (action_id == TRAY_ACTION_SHOW) {
        if (G.window) {
            gtk_widget_set_visible(G.window, TRUE);
            g_atomic_int_set(&G.window_visible, 1);
            gtk_window_present(GTK_WINDOW(G.window));
            goOnWindowShown();
        }
    } else if (action_id == TRAY_ACTION_RUN) {
        goOnTrayRun();
    } else if (action_id == TRAY_ACTION_QUIT) {
        goOnTrayQuit();
    }
}

// === BUILD MAIN WINDOW ===
static void on_activate(GtkApplication *app, gpointer user_data) {
    const char *title = (const char *)user_data;

    if (G.window) {
        gtk_widget_set_visible(G.window, TRUE);
        g_atomic_int_set(&G.window_visible, 1);
        gtk_window_present(GTK_WINDOW(G.window));
        return;
    }

    GtkCssProvider *css = gtk_css_provider_new();
    gtk_css_provider_load_from_string(css, APP_CSS);
    gtk_style_context_add_provider_for_display(
        gdk_display_get_default(),
        GTK_STYLE_PROVIDER(css),
        GTK_STYLE_PROVIDER_PRIORITY_APPLICATION
    );
    g_object_unref(css);

    GtkWidget *win = gtk_application_window_new(app);
    gtk_window_set_default_icon_name("com.community.arknights.linuxlauncher");
    gtk_window_set_title(GTK_WINDOW(win), title ? title : "Archknights");
    gtk_window_set_default_size(GTK_WINDOW(win), 1180, 664);
    gtk_widget_add_css_class(win, "main-win");
    g_signal_connect(win, "close-request", G_CALLBACK(on_main_window_close_request), NULL);
    G.window = win;
    G.quitting = 0;
    if (!G.app_held) {
        g_application_hold(G_APPLICATION(app));
        G.app_held = 1;
    }

    GtkWidget *overlay = gtk_overlay_new();
    gtk_widget_add_css_class(overlay, "hero-canvas");
    gtk_window_set_child(GTK_WINDOW(win), overlay);

    // Full-bleed hero artwork
    G.bg_picture = gtk_picture_new();
    gtk_picture_set_content_fit(GTK_PICTURE(G.bg_picture), GTK_CONTENT_FIT_COVER);
    gtk_widget_set_hexpand(G.bg_picture, TRUE);
    gtk_widget_set_vexpand(G.bg_picture, TRUE);
    gtk_overlay_set_child(GTK_OVERLAY(overlay), G.bg_picture);

    // Cinematic vignette + main layout shell
    GtkWidget *shell = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
    gtk_widget_add_css_class(shell, "cinematic-vignette");
    gtk_widget_set_hexpand(shell, TRUE);
    gtk_widget_set_vexpand(shell, TRUE);
    gtk_overlay_add_overlay(GTK_OVERLAY(overlay), shell);

    // === 1. MINIMALIST FLOATING TOP HEADER ===
    GtkWidget *hdr = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_add_css_class(hdr, "top-header");
    gtk_box_append(GTK_BOX(shell), hdr);

    GtkWidget *icon_frame = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_add_css_class(icon_frame, "client-icon-frame");
    gtk_widget_set_overflow(icon_frame, GTK_OVERFLOW_HIDDEN);
    gtk_widget_set_valign(icon_frame, GTK_ALIGN_CENTER);
    G.client_icon_pic = gtk_image_new();
    gtk_image_set_pixel_size(GTK_IMAGE(G.client_icon_pic), 38);
    gtk_widget_set_size_request(G.client_icon_pic, 38, 38);
    gtk_box_append(GTK_BOX(icon_frame), G.client_icon_pic);

    GtkWidget *wm = gtk_label_new("ARKNIGHTS");
    gtk_widget_add_css_class(wm, "wordmark");
    GtkWidget *en_tag = gtk_label_new("EN");
    gtk_widget_add_css_class(en_tag, "wordmark-accent");
    G.subtitle_lbl = gtk_label_new("RHODES ISLAND // LINUX CLIENT");
    gtk_widget_add_css_class(G.subtitle_lbl, "wordmark-sub");
    gtk_widget_set_margin_start(G.subtitle_lbl, 6);

    G.status_dot = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_add_css_class(G.status_dot, "status-dot");
    gtk_widget_set_valign(G.status_dot, GTK_ALIGN_CENTER);
    gtk_widget_set_margin_start(G.status_dot, 14);
    G.status_lbl = gtk_label_new("Connecting...");
    gtk_widget_add_css_class(G.status_lbl, "status-txt");

    GtkWidget *hdr_spacer = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_set_hexpand(hdr_spacer, TRUE);

    G.btn_lang = gtk_menu_button_new();
    gtk_menu_button_set_label(GTK_MENU_BUTTON(G.btn_lang), "🌐 EN");
    gtk_widget_add_css_class(G.btn_lang, "hdr-btn");
    G.lang_popover = gtk_popover_new();
    gtk_widget_add_css_class(G.lang_popover, "dark-pop");
    GtkWidget *lang_box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    static const struct { const char *code; const char *label; } LANG_OPTS[] = {
        {"en", "English"},
        {"id", "Bahasa Indonesia"},
        {"ja", "日本語 (Japanese)"},
        {"zh", "简体中文 (Chinese)"},
        {"ko", "한국어 (Korean)"},
    };
    for (int i = 0; i < 5; i++) {
        GtkWidget *lb = gtk_button_new_with_label(LANG_OPTS[i].label);
        gtk_widget_add_css_class(lb, "pop-item");
        gtk_widget_set_halign(lb, GTK_ALIGN_FILL);
        g_signal_connect(lb, "clicked", G_CALLBACK(on_lang_item_clicked), (gpointer)LANG_OPTS[i].code);
        gtk_box_append(GTK_BOX(lang_box), lb);
    }
    gtk_popover_set_child(GTK_POPOVER(G.lang_popover), lang_box);
    gtk_menu_button_set_popover(GTK_MENU_BUTTON(G.btn_lang), G.lang_popover);

    G.btn_console = gtk_button_new_with_label("Console");
    G.btn_settings = gtk_button_new_with_label("Settings");
    gtk_widget_add_css_class(G.btn_console, "hdr-btn");
    gtk_widget_add_css_class(G.btn_settings, "hdr-btn");
    g_signal_connect(G.btn_console, "clicked", G_CALLBACK(on_console_clicked), NULL);
    g_signal_connect(G.btn_settings, "clicked", G_CALLBACK(on_settings_clicked), NULL);

    gtk_box_append(GTK_BOX(hdr), icon_frame);
    gtk_box_append(GTK_BOX(hdr), wm);
    gtk_box_append(GTK_BOX(hdr), en_tag);
    gtk_box_append(GTK_BOX(hdr), G.subtitle_lbl);
    gtk_box_append(GTK_BOX(hdr), G.status_dot);
    gtk_box_append(GTK_BOX(hdr), G.status_lbl);
    gtk_box_append(GTK_BOX(hdr), hdr_spacer);
    gtk_box_append(GTK_BOX(hdr), G.btn_lang);
    gtk_box_append(GTK_BOX(hdr), G.btn_console);
    gtk_box_append(GTK_BOX(hdr), G.btn_settings);

    // === 2. FLOATING TOAST / NOTICE REVEALER ===
    G.toast_revealer = gtk_revealer_new();
    gtk_revealer_set_transition_type(GTK_REVEALER(G.toast_revealer), GTK_REVEALER_TRANSITION_TYPE_SLIDE_DOWN);
    gtk_revealer_set_transition_duration(GTK_REVEALER(G.toast_revealer), 260);
    gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), FALSE);
    gtk_widget_set_halign(G.toast_revealer, GTK_ALIGN_CENTER);

    G.toast_box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_add_css_class(G.toast_box, "toast-bar");
    G.toast_tag = gtk_label_new("NOTICE");
    gtk_widget_add_css_class(G.toast_tag, "toast-tag");
    G.toast_lbl = gtk_label_new("");
    gtk_widget_add_css_class(G.toast_lbl, "toast-lbl");
    gtk_label_set_max_width_chars(GTK_LABEL(G.toast_lbl), 72);
    gtk_label_set_wrap(GTK_LABEL(G.toast_lbl), TRUE);
    G.toast_action_btn = gtk_button_new_with_label("Update & Restart");
    gtk_widget_add_css_class(G.toast_action_btn, "toast-action-btn");
    gtk_widget_set_valign(G.toast_action_btn, GTK_ALIGN_CENTER);
    gtk_widget_set_visible(G.toast_action_btn, FALSE);
    g_signal_connect(G.toast_action_btn, "clicked", G_CALLBACK(on_toast_action_clicked), NULL);
    GtkWidget *toast_x = gtk_button_new_with_label("×");
    gtk_widget_add_css_class(toast_x, "news-tab");
    g_signal_connect(toast_x, "clicked", G_CALLBACK(on_toast_close), NULL);
    gtk_box_append(GTK_BOX(G.toast_box), G.toast_tag);
    gtk_box_append(GTK_BOX(G.toast_box), G.toast_lbl);
    gtk_box_append(GTK_BOX(G.toast_box), G.toast_action_btn);
    gtk_box_append(GTK_BOX(G.toast_box), toast_x);
    gtk_revealer_set_child(GTK_REVEALER(G.toast_revealer), G.toast_box);
    gtk_box_append(GTK_BOX(shell), G.toast_revealer);

    // === 3. OPEN MIDDLE HERO SPACE + RIGHT SOCIAL RAIL ===
    GtkWidget *mid = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_set_vexpand(mid, TRUE);
    gtk_widget_set_margin_end(mid, 22);
    gtk_box_append(GTK_BOX(shell), mid);

    GtkWidget *mid_spacer = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_set_hexpand(mid_spacer, TRUE);
    gtk_box_append(GTK_BOX(mid), mid_spacer);

    G.social_rail = gtk_box_new(GTK_ORIENTATION_VERTICAL, 4);
    gtk_widget_add_css_class(G.social_rail, "social-rail");
    gtk_widget_set_valign(G.social_rail, GTK_ALIGN_CENTER);
    gtk_widget_set_visible(G.social_rail, FALSE);
    gtk_box_append(GTK_BOX(mid), G.social_rail);

    // === 4. BOTTOM ANCHORED ROW (LEFT: MEDIA DOCK | RIGHT: LAUNCH DOCK) ===
    GtkWidget *bottom = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 24);
    gtk_widget_set_margin_start(bottom, 24);
    gtk_widget_set_margin_end(bottom, 24);
    gtk_widget_set_margin_bottom(bottom, 22);
    gtk_widget_set_valign(bottom, GTK_ALIGN_END);
    gtk_box_append(GTK_BOX(shell), bottom);

    // --- BOTTOM-LEFT: COMPACT FLOATING BANNER + NEWS DOCK ---
    GtkWidget *media_dock = gtk_box_new(GTK_ORIENTATION_VERTICAL, 8);
    gtk_widget_add_css_class(media_dock, "media-dock");
    gtk_widget_set_size_request(media_dock, 430, -1);
    gtk_widget_set_valign(media_dock, GTK_ALIGN_END);
    gtk_box_append(GTK_BOX(bottom), media_dock);

    GtkWidget *banner_ov = gtk_overlay_new();
    gtk_widget_add_css_class(banner_ov, "banner-box");
    gtk_widget_set_size_request(banner_ov, 410, 178);
    gtk_widget_set_overflow(banner_ov, GTK_OVERFLOW_HIDDEN);

    G.banner_stack = gtk_stack_new();
    gtk_stack_set_transition_type(GTK_STACK(G.banner_stack), GTK_STACK_TRANSITION_TYPE_SLIDE_LEFT_RIGHT);
    gtk_stack_set_transition_duration(GTK_STACK(G.banner_stack), 320);

    G.banner_pic_a = gtk_picture_new();
    gtk_picture_set_content_fit(GTK_PICTURE(G.banner_pic_a), GTK_CONTENT_FIT_COVER);
    G.banner_pic_b = gtk_picture_new();
    gtk_picture_set_content_fit(GTK_PICTURE(G.banner_pic_b), GTK_CONTENT_FIT_COVER);
    gtk_stack_add_named(GTK_STACK(G.banner_stack), G.banner_pic_a, "a");
    gtk_stack_add_named(GTK_STACK(G.banner_stack), G.banner_pic_b, "b");
    gtk_stack_set_visible_child_name(GTK_STACK(G.banner_stack), "a");
    G.banner_active_slot = 0;

    GtkGesture *bclick = gtk_gesture_click_new();
    g_signal_connect(bclick, "released", G_CALLBACK(on_banner_clicked), NULL);
    gtk_widget_add_controller(G.banner_stack, GTK_EVENT_CONTROLLER(bclick));
    gtk_overlay_set_child(GTK_OVERLAY(banner_ov), G.banner_stack);

    G.banner_placeholder = gtk_label_new("RHODES ISLAND // OFFICIAL FEED");
    gtk_widget_add_css_class(G.banner_placeholder, "wordmark-sub");
    gtk_overlay_add_overlay(GTK_OVERLAY(banner_ov), G.banner_placeholder);

    GtkWidget *b_prev = gtk_button_new_with_label("‹");
    gtk_widget_add_css_class(b_prev, "banner-arrow");
    gtk_widget_set_halign(b_prev, GTK_ALIGN_START);
    gtk_widget_set_valign(b_prev, GTK_ALIGN_CENTER);
    gtk_widget_set_margin_start(b_prev, 6);
    g_signal_connect(b_prev, "clicked", G_CALLBACK(on_banner_prev), NULL);
    gtk_overlay_add_overlay(GTK_OVERLAY(banner_ov), b_prev);

    GtkWidget *b_next = gtk_button_new_with_label("›");
    gtk_widget_add_css_class(b_next, "banner-arrow");
    gtk_widget_set_halign(b_next, GTK_ALIGN_END);
    gtk_widget_set_valign(b_next, GTK_ALIGN_CENTER);
    gtk_widget_set_margin_end(b_next, 6);
    g_signal_connect(b_next, "clicked", G_CALLBACK(on_banner_next), NULL);
    gtk_overlay_add_overlay(GTK_OVERLAY(banner_ov), b_next);

    G.banner_counter_lbl = gtk_label_new("");
    gtk_widget_add_css_class(G.banner_counter_lbl, "banner-counter");
    gtk_widget_set_halign(G.banner_counter_lbl, GTK_ALIGN_END);
    gtk_widget_set_valign(G.banner_counter_lbl, GTK_ALIGN_END);
    gtk_widget_set_margin_end(G.banner_counter_lbl, 8);
    gtk_widget_set_margin_bottom(G.banner_counter_lbl, 6);
    gtk_widget_set_visible(G.banner_counter_lbl, FALSE);
    gtk_overlay_add_overlay(GTK_OVERLAY(banner_ov), G.banner_counter_lbl);
    gtk_box_append(GTK_BOX(media_dock), banner_ov);

    // Compact news header & 4-item list
    GtkWidget *nhdr = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
    G.news_tabs_box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 4);
    gtk_widget_set_hexpand(G.news_tabs_box, TRUE);
    G.official_site_btn = gtk_button_new_with_label("Official ↗");
    gtk_widget_add_css_class(G.official_site_btn, "news-tab");
    g_signal_connect(G.official_site_btn, "clicked", G_CALLBACK(on_official_site_clicked), NULL);
    gtk_box_append(GTK_BOX(nhdr), G.news_tabs_box);
    gtk_box_append(GTK_BOX(nhdr), G.official_site_btn);
    gtk_box_append(GTK_BOX(media_dock), nhdr);

    GtkWidget *nscroll = gtk_scrolled_window_new();
    gtk_widget_set_size_request(nscroll, -1, 108);
    G.news_list_box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(nscroll), G.news_list_box);
    gtk_box_append(GTK_BOX(media_dock), nscroll);

    // Spacer between bottom-left and bottom-right
    GtkWidget *bot_spacer = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
    gtk_widget_set_hexpand(bot_spacer, TRUE);
    gtk_box_append(GTK_BOX(bottom), bot_spacer);

    // --- BOTTOM-RIGHT: HERO LAUNCH DOCK ---
    GtkWidget *launch_dock = gtk_box_new(GTK_ORIENTATION_VERTICAL, 10);
    gtk_widget_add_css_class(launch_dock, "launch-dock");
    gtk_widget_set_valign(launch_dock, GTK_ALIGN_END);
    gtk_box_append(GTK_BOX(bottom), launch_dock);

    // Runner warning revealer
    G.runner_warn_revealer = gtk_revealer_new();
    gtk_revealer_set_transition_type(GTK_REVEALER(G.runner_warn_revealer), GTK_REVEALER_TRANSITION_TYPE_SLIDE_UP);
    gtk_revealer_set_transition_duration(GTK_REVEALER(G.runner_warn_revealer), 220);
    G.runner_warn_lbl = gtk_label_new("Wine / Proton belum terdeteksi — Anda tetap bisa mengunduh & update game sekarang.");
    gtk_widget_add_css_class(G.runner_warn_lbl, "runner-warn");
    gtk_label_set_wrap(GTK_LABEL(G.runner_warn_lbl), TRUE);
    gtk_widget_set_halign(G.runner_warn_lbl, GTK_ALIGN_START);
    gtk_revealer_set_child(GTK_REVEALER(G.runner_warn_revealer), G.runner_warn_lbl);
    gtk_box_append(GTK_BOX(launch_dock), G.runner_warn_revealer);

    // Subtle version & runner telemetry line
    GtkWidget *meta_row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    G.meta_version_lbl = gtk_label_new("Checking version...");
    gtk_widget_add_css_class(G.meta_version_lbl, "meta-strip");
    gtk_widget_set_hexpand(G.meta_version_lbl, TRUE);
    gtk_widget_set_halign(G.meta_version_lbl, GTK_ALIGN_START);
    G.meta_runner_lbl = gtk_label_new("Runner: Auto");
    gtk_widget_add_css_class(G.meta_runner_lbl, "meta-runner");
    gtk_box_append(GTK_BOX(meta_row), G.meta_version_lbl);
    gtk_box_append(GTK_BOX(meta_row), G.meta_runner_lbl);
    gtk_box_append(GTK_BOX(launch_dock), meta_row);

    // Inline Custom Download Path Bar
    GtkWidget *path_bar = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_add_css_class(path_bar, "path-bar");
    GtkWidget *path_col = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    gtk_widget_set_hexpand(path_col, TRUE);
    G.path_dir_lbl = gtk_label_new("~/Games/YostarGames/Archknights");
    gtk_widget_add_css_class(G.path_dir_lbl, "path-dir");
    gtk_widget_set_halign(G.path_dir_lbl, GTK_ALIGN_START);
    gtk_label_set_ellipsize(GTK_LABEL(G.path_dir_lbl), PANGO_ELLIPSIZE_MIDDLE);
    G.path_disk_lbl = gtk_label_new("Free: —");
    gtk_widget_add_css_class(G.path_disk_lbl, "path-disk");
    gtk_widget_set_halign(G.path_disk_lbl, GTK_ALIGN_START);
    gtk_box_append(GTK_BOX(path_col), G.path_dir_lbl);
    gtk_box_append(GTK_BOX(path_col), G.path_disk_lbl);

    G.btn_change_dir = gtk_button_new_with_label("Change Folder");
    gtk_widget_add_css_class(G.btn_change_dir, "path-btn");
    gtk_widget_set_valign(G.btn_change_dir, GTK_ALIGN_CENTER);
    g_signal_connect(G.btn_change_dir, "clicked", G_CALLBACK(on_change_dir_clicked), NULL);
    gtk_box_append(GTK_BOX(path_bar), path_col);
    gtk_box_append(GTK_BOX(path_bar), G.btn_change_dir);
    gtk_box_append(GTK_BOX(launch_dock), path_bar);

    // Animated Action Stack: "launch" vs "progress"
    G.action_stack = gtk_stack_new();
    gtk_stack_set_transition_type(GTK_STACK(G.action_stack), GTK_STACK_TRANSITION_TYPE_CROSSFADE);
    gtk_stack_set_transition_duration(GTK_STACK(G.action_stack), 240);
    gtk_box_append(GTK_BOX(launch_dock), G.action_stack);

    // Page 1: Launch Row (Hero CTA + More Popover Menu)
    GtkWidget *launch_row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    G.btn_primary = gtk_button_new_with_label("CHECKING...");
    gtk_widget_add_css_class(G.btn_primary, "cta-hero");
    gtk_widget_set_hexpand(G.btn_primary, TRUE);
    gtk_widget_set_sensitive(G.btn_primary, FALSE);
    g_signal_connect(G.btn_primary, "clicked", G_CALLBACK(on_primary_clicked), NULL);

    G.btn_more = gtk_menu_button_new();
    gtk_menu_button_set_label(GTK_MENU_BUTTON(G.btn_more), "⋯");
    gtk_menu_button_set_direction(GTK_MENU_BUTTON(G.btn_more), GTK_ARROW_NONE);
    gtk_widget_add_css_class(G.btn_more, "more-btn");

    // Popover menu properly owned by GtkMenuButton (zero GTK finalize warnings)
    G.more_popover = gtk_popover_new();
    gtk_widget_add_css_class(G.more_popover, "dark-pop");
    gtk_popover_set_position(GTK_POPOVER(G.more_popover), GTK_POS_TOP);
    GtkWidget *pbox = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    G.menu_refresh = gtk_button_new_with_label("Check Updates");
    G.menu_repair = gtk_button_new_with_label("Verify & Repair (CRC64)");
    G.menu_open_dir = gtk_button_new_with_label("Open Game Folder");
    G.menu_uninstall = gtk_button_new_with_label("Uninstall Game");
    gtk_widget_add_css_class(G.menu_refresh, "pop-item");
    gtk_widget_add_css_class(G.menu_repair, "pop-item");
    gtk_widget_add_css_class(G.menu_open_dir, "pop-item");
    gtk_widget_add_css_class(G.menu_uninstall, "pop-item");
    gtk_widget_add_css_class(G.menu_uninstall, "danger");
    g_signal_connect(G.menu_refresh, "clicked", G_CALLBACK(on_menu_refresh), NULL);
    g_signal_connect(G.menu_repair, "clicked", G_CALLBACK(on_menu_repair), NULL);
    g_signal_connect(G.menu_open_dir, "clicked", G_CALLBACK(on_menu_open_dir), NULL);
    g_signal_connect(G.menu_uninstall, "clicked", G_CALLBACK(on_menu_uninstall), NULL);
    gtk_box_append(GTK_BOX(pbox), G.menu_refresh);
    gtk_box_append(GTK_BOX(pbox), G.menu_repair);
    gtk_box_append(GTK_BOX(pbox), G.menu_open_dir);
    gtk_box_append(GTK_BOX(pbox), G.menu_uninstall);
    gtk_popover_set_child(GTK_POPOVER(G.more_popover), pbox);
    gtk_menu_button_set_popover(GTK_MENU_BUTTON(G.btn_more), G.more_popover);

    gtk_box_append(GTK_BOX(launch_row), G.btn_primary);
    gtk_box_append(GTK_BOX(launch_row), G.btn_more);
    gtk_stack_add_named(GTK_STACK(G.action_stack), launch_row, "launch");

    // Page 2: Smooth Progress Card
    GtkWidget *prog_card = gtk_box_new(GTK_ORIENTATION_VERTICAL, 6);
    gtk_widget_add_css_class(prog_card, "progress-card");
    GtkWidget *ptop = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    G.progress_msg_lbl = gtk_label_new("Downloading...");
    gtk_widget_add_css_class(G.progress_msg_lbl, "prog-msg");
    gtk_widget_set_hexpand(G.progress_msg_lbl, TRUE);
    gtk_widget_set_halign(G.progress_msg_lbl, GTK_ALIGN_START);
    G.progress_pct_lbl = gtk_label_new("0%");
    gtk_widget_add_css_class(G.progress_pct_lbl, "prog-pct");
    G.btn_pause = gtk_button_new_with_label("Pause");
    gtk_widget_add_css_class(G.btn_pause, "path-btn");
    g_signal_connect(G.btn_pause, "clicked", G_CALLBACK(on_pause_clicked), NULL);
    gtk_box_append(GTK_BOX(ptop), G.progress_msg_lbl);
    gtk_box_append(GTK_BOX(ptop), G.progress_pct_lbl);
    gtk_box_append(GTK_BOX(ptop), G.btn_pause);

    G.progress_bar = gtk_progress_bar_new();
    G.progress_meta_lbl = gtk_label_new("0 B / 0 B · 0 B/s · ETA --");
    gtk_widget_add_css_class(G.progress_meta_lbl, "prog-meta");
    gtk_widget_set_halign(G.progress_meta_lbl, GTK_ALIGN_START);
    G.progress_file_lbl = gtk_label_new("");
    gtk_widget_add_css_class(G.progress_file_lbl, "prog-file");
    gtk_widget_set_halign(G.progress_file_lbl, GTK_ALIGN_START);
    gtk_label_set_ellipsize(GTK_LABEL(G.progress_file_lbl), PANGO_ELLIPSIZE_MIDDLE);

    gtk_box_append(GTK_BOX(prog_card), ptop);
    gtk_box_append(GTK_BOX(prog_card), G.progress_bar);
    gtk_box_append(GTK_BOX(prog_card), G.progress_meta_lbl);
    gtk_box_append(GTK_BOX(prog_card), G.progress_file_lbl);
    gtk_stack_add_named(GTK_STACK(G.action_stack), prog_card, "progress");

    gtk_stack_set_visible_child_name(GTK_STACK(G.action_stack), "launch");

    gtk_window_present(GTK_WINDOW(win));
    g_atomic_int_set(&G.window_visible, 1);
    goOnAppReady();
}

int gtk_ui_run(const char *app_title) {
    GtkApplication *app = gtk_application_new("com.community.arknights.linuxlauncher", G_APPLICATION_DEFAULT_FLAGS);
    G.app = app;
    g_signal_connect(app, "activate", G_CALLBACK(on_activate), (gpointer)app_title);
    int status = g_application_run(G_APPLICATION(app), 0, NULL);
    tray_shutdown();
    g_atomic_int_set(&G.window_visible, 0);
    g_atomic_int_set(&G.console_open, 0);
    for (int i = 0; i < 16; i++) {
        g_atomic_int_set(&G.banner_cached[i], 0);
        if (G.banner_cache[i]) {
            g_object_unref(G.banner_cache[i]);
            G.banner_cache[i] = NULL;
        }
    }
    g_object_unref(app);
    G.app = NULL;
    G.window = NULL;
    return status;
}

static void on_tray_log(const char *msg) {
    if (msg && msg[0]) {
        goOnTrayLog((char *)msg);
    }
}

typedef struct {
    char *icon_name;
    char *icon_theme_path;
    unsigned char *argb24;
    unsigned char *argb32;
    unsigned char *argb64;
} TrayInitPayload;

static gboolean init_tray_idle(gpointer data) {
    TrayInitPayload *p = (TrayInitPayload *)data;
    tray_init(p->icon_name, p->icon_theme_path, p->argb24, p->argb32, p->argb64, on_tray_action, on_tray_log);
    g_free(p->icon_name);
    g_free(p->icon_theme_path);
    g_free(p->argb24);
    g_free(p->argb32);
    g_free(p->argb64);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_init_tray(const char *icon_name, const char *icon_theme_path, const unsigned char *argb24, const unsigned char *argb32, const unsigned char *argb64) {
    TrayInitPayload *p = g_new0(TrayInitPayload, 1);
    p->icon_name = (icon_name && icon_name[0]) ? dup_str(icon_name) : NULL;
    p->icon_theme_path = (icon_theme_path && icon_theme_path[0]) ? dup_str(icon_theme_path) : NULL;
    if (argb24) p->argb24 = g_memdup2(argb24, 24 * 24 * 4);
    if (argb32) p->argb32 = g_memdup2(argb32, 32 * 32 * 4);
    if (argb64) p->argb64 = g_memdup2(argb64, 64 * 64 * 4);
    g_idle_add(init_tray_idle, p);
}

void gtk_ui_update_tray_labels(const char *run_label, const char *show_label, const char *quit_label) {
    tray_update_labels(run_label, show_label, quit_label);
}

static gboolean show_window_idle(gpointer data) {
    (void)data;
    if (G.window) {
        gtk_widget_set_visible(G.window, TRUE);
        g_atomic_int_set(&G.window_visible, 1);
        gtk_window_present(GTK_WINDOW(G.window));
        goOnWindowShown();
    }
    return G_SOURCE_REMOVE;
}

void gtk_ui_show_window(void) {
    g_idle_add(show_window_idle, NULL);
}

static gboolean quit_app_idle(gpointer data) {
    (void)data;
    G.quitting = 1;
    g_atomic_int_set(&G.window_visible, 0);
    g_atomic_int_set(&G.console_open, 0);
    if (G.console_win) gtk_window_close(GTK_WINDOW(G.console_win));
    if (G.settings_win) gtk_window_close(GTK_WINDOW(G.settings_win));
    if (G.window) gtk_window_destroy(GTK_WINDOW(G.window));
    G.window = NULL;
    if (G.app_held && G.app) {
        G.app_held = 0;
        g_application_release(G_APPLICATION(G.app));
    }
    if (G.app) {
        g_application_quit(G_APPLICATION(G.app));
    }
    return G_SOURCE_REMOVE;
}

void gtk_ui_quit(void) {
    g_idle_add(quit_app_idle, NULL);
}

int gtk_ui_is_window_visible(void) {
    return g_atomic_int_get(&G.window_visible) ? 1 : 0;
}

// === THREAD-SAFE UI UPDATES ===

typedef struct {
    int server_online;
    char *server_pill_text;
    char *runner_pill_text;
    int runner_ok;
    char *notice_text;
    char *local_version;
    char *server_version;
    char *client_size;
    char *disk_free;
    char *game_dir;
    char *primary_label;
    int primary_enabled;
    int primary_running;
    int show_pause;
    int show_runner_warning;
    char *error_text;
} SnapPayload;

static gboolean apply_snap_idle(gpointer data) {
    SnapPayload *p = (SnapPayload *)data;
    if (G.window) {
        gtk_label_set_text(GTK_LABEL(G.status_lbl), p->server_pill_text);
        gtk_widget_remove_css_class(G.status_dot, "online");
        gtk_widget_remove_css_class(G.status_dot, "offline");
        gtk_widget_add_css_class(G.status_dot, p->server_online ? "online" : "offline");

        char *meta = g_strdup_printf("Local: %s  ·  Server: %s  ·  %s", p->local_version, p->server_version, p->client_size);
        gtk_label_set_text(GTK_LABEL(G.meta_version_lbl), meta);
        g_free(meta);

        gtk_label_set_text(GTK_LABEL(G.meta_runner_lbl), p->runner_pill_text);
        gtk_revealer_set_reveal_child(GTK_REVEALER(G.runner_warn_revealer), p->show_runner_warning ? TRUE : FALSE);

        gtk_label_set_text(GTK_LABEL(G.path_dir_lbl), p->game_dir);
        char *disk_s = g_strdup_printf("Free disk: %s", p->disk_free);
        gtk_label_set_text(GTK_LABEL(G.path_disk_lbl), disk_s);
        g_free(disk_s);

        gtk_button_set_label(GTK_BUTTON(G.btn_primary), p->primary_label);
        gtk_widget_set_sensitive(G.btn_primary, p->primary_enabled ? TRUE : FALSE);
        if (p->primary_running) {
            gtk_widget_add_css_class(G.btn_primary, "running");
        } else {
            gtk_widget_remove_css_class(G.btn_primary, "running");
        }
        gtk_widget_set_sensitive(G.btn_pause, p->show_pause ? TRUE : FALSE);

        // Floating toast (only reveal when message changes, so dismissing stays dismissed)
        if (p->error_text && p->error_text[0]) {
            if (!G.last_toast_text || strcmp(G.last_toast_text, p->error_text) != 0) {
                g_free(G.last_toast_text);
                G.last_toast_text = g_strdup(p->error_text);
                gtk_widget_remove_css_class(G.toast_box, "update");
                gtk_widget_add_css_class(G.toast_box, "err");
                gtk_label_set_text(GTK_LABEL(G.toast_tag), "ALERT");
                gtk_label_set_text(GTK_LABEL(G.toast_lbl), p->error_text);
                if (G.toast_action_btn) gtk_widget_set_visible(G.toast_action_btn, FALSE);
                gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), TRUE);
            }
        } else if (p->notice_text && p->notice_text[0]) {
            if (!G.last_toast_text || strcmp(G.last_toast_text, p->notice_text) != 0) {
                g_free(G.last_toast_text);
                G.last_toast_text = g_strdup(p->notice_text);
                gtk_widget_remove_css_class(G.toast_box, "err");
                gtk_widget_remove_css_class(G.toast_box, "update");
                gtk_label_set_text(GTK_LABEL(G.toast_tag), "NOTICE");
                gtk_label_set_text(GTK_LABEL(G.toast_lbl), p->notice_text);
                if (G.toast_action_btn) gtk_widget_set_visible(G.toast_action_btn, FALSE);
                gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), TRUE);
            }
        } else if (G.last_toast_text && G.last_toast_text[0]) {
            // Do not auto-hide an active client update notification toast
            if (!gtk_widget_has_css_class(G.toast_box, "update")) {
                g_free(G.last_toast_text);
                G.last_toast_text = NULL;
                gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), FALSE);
            }
        }
    }
    g_free(p->server_pill_text);
    g_free(p->runner_pill_text);
    g_free(p->notice_text);
    g_free(p->local_version);
    g_free(p->server_version);
    g_free(p->client_size);
    g_free(p->disk_free);
    g_free(p->game_dir);
    g_free(p->primary_label);
    g_free(p->error_text);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_apply_snapshot(const UiSnapshot *s) {
    SnapPayload *p = g_new0(SnapPayload, 1);
    p->server_online = s->server_online;
    p->server_pill_text = dup_str(s->server_pill_text);
    p->runner_pill_text = dup_str(s->runner_pill_text);
    p->runner_ok = s->runner_ok;
    p->notice_text = dup_str(s->notice_text);
    p->local_version = dup_str(s->local_version);
    p->server_version = dup_str(s->server_version);
    p->client_size = dup_str(s->client_size);
    p->disk_free = dup_str(s->disk_free);
    p->game_dir = dup_str(s->game_dir);
    p->primary_label = dup_str(s->primary_label);
    p->primary_enabled = s->primary_enabled;
    p->primary_running = s->primary_running;
    p->show_pause = s->show_pause;
    p->show_runner_warning = s->show_runner_warning;
    p->error_text = dup_str(s->error_text);
    g_idle_add(apply_snap_idle, p);
}

typedef struct {
    int visible;
    double fraction;
    char *message;
    char *percent_text;
    char *bytes_text;
    char *speed_text;
    char *eta_text;
    char *files_text;
    char *current_file;
} ProgPayload;

static gboolean apply_prog_idle(gpointer data) {
    ProgPayload *p = (ProgPayload *)data;
    if (G.window) {
        gtk_stack_set_visible_child_name(GTK_STACK(G.action_stack), p->visible ? "progress" : "launch");
        gtk_widget_set_sensitive(G.btn_change_dir, p->visible ? FALSE : TRUE);
        if (p->visible) {
            gtk_label_set_text(GTK_LABEL(G.progress_msg_lbl), p->message);
            gtk_label_set_text(GTK_LABEL(G.progress_pct_lbl), p->percent_text);
            animate_progress_to(p->fraction);
            char *meta = g_strdup_printf("%s  ·  %s  ·  %s  ·  %s", p->bytes_text, p->speed_text, p->eta_text, p->files_text);
            gtk_label_set_text(GTK_LABEL(G.progress_meta_lbl), meta);
            g_free(meta);
            gtk_label_set_text(GTK_LABEL(G.progress_file_lbl), p->current_file);
        } else {
            G.prog_current = 0;
            G.prog_target = 0;
        }
    }
    g_free(p->message);
    g_free(p->percent_text);
    g_free(p->bytes_text);
    g_free(p->speed_text);
    g_free(p->eta_text);
    g_free(p->files_text);
    g_free(p->current_file);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_apply_progress(const UiProgress *pr) {
    ProgPayload *p = g_new0(ProgPayload, 1);
    p->visible = pr->visible;
    p->fraction = pr->fraction;
    p->message = dup_str(pr->message);
    p->percent_text = dup_str(pr->percent_text);
    p->bytes_text = dup_str(pr->bytes_text);
    p->speed_text = dup_str(pr->speed_text);
    p->eta_text = dup_str(pr->eta_text);
    p->files_text = dup_str(pr->files_text);
    p->current_file = dup_str(pr->current_file);
    g_idle_add(apply_prog_idle, p);
}

typedef struct {
    unsigned char *bytes;
    int len;
    int is_bg;
    int banner_idx;
    char *jump_url;
    char *counter_text;
    int direction;
} ImgPayload;

static void present_banner_texture(GdkTexture *tex, const char *jump_url, const char *counter_text, int direction) {
    int next_slot = 1 - G.banner_active_slot;
    GtkWidget *target_pic = (next_slot == 0) ? G.banner_pic_a : G.banner_pic_b;
    const char *target_name = (next_slot == 0) ? "a" : "b";

    gtk_picture_set_paintable(GTK_PICTURE(target_pic), GDK_PAINTABLE(tex));
    GtkStackTransitionType trans = GTK_STACK_TRANSITION_TYPE_CROSSFADE;
    if (direction > 0) trans = GTK_STACK_TRANSITION_TYPE_SLIDE_LEFT;
    else if (direction < 0) trans = GTK_STACK_TRANSITION_TYPE_SLIDE_RIGHT;
    gtk_stack_set_transition_type(GTK_STACK(G.banner_stack), trans);
    gtk_stack_set_visible_child_name(GTK_STACK(G.banner_stack), target_name);
    G.banner_active_slot = next_slot;

    gtk_widget_set_visible(G.banner_placeholder, FALSE);
    g_free(G.banner_jump_url);
    G.banner_jump_url = g_strdup(jump_url);
    if (counter_text && counter_text[0]) {
        gtk_label_set_text(GTK_LABEL(G.banner_counter_lbl), counter_text);
        gtk_widget_set_visible(G.banner_counter_lbl, TRUE);
    }
}

static gboolean apply_img_idle(gpointer data) {
    ImgPayload *p = (ImgPayload *)data;
    if (G.window) {
        if (p->is_bg == 0 && p->bytes == NULL && p->banner_idx >= 0 && p->banner_idx < 16 && G.banner_cache[p->banner_idx]) {
            present_banner_texture(G.banner_cache[p->banner_idx], p->jump_url, p->counter_text, p->direction);
        } else if (p->bytes && p->len > 0) {
            GBytes *gb = g_bytes_new_take(p->bytes, (gsize)p->len);
            p->bytes = NULL;
            GError *err = NULL;
            GdkTexture *tex = gdk_texture_new_from_bytes(gb, &err);
            g_bytes_unref(gb);
            if (tex) {
                if (p->is_bg == 1) {
                    gtk_picture_set_paintable(GTK_PICTURE(G.bg_picture), GDK_PAINTABLE(tex));
                    g_object_unref(tex);
                } else if (p->is_bg == 2) {
                    if (G.client_icon_pic) {
                        gtk_image_set_from_paintable(GTK_IMAGE(G.client_icon_pic), GDK_PAINTABLE(tex));
                    }
                    g_object_unref(tex);
                } else {
                    if (p->banner_idx >= 0 && p->banner_idx < 16) {
                        if (G.banner_cache[p->banner_idx]) g_object_unref(G.banner_cache[p->banner_idx]);
                        G.banner_cache[p->banner_idx] = tex; // keep cached reference (no re-decode!)
                        g_atomic_int_set(&G.banner_cached[p->banner_idx], 1);
                        present_banner_texture(tex, p->jump_url, p->counter_text, p->direction);
                    } else {
                        present_banner_texture(tex, p->jump_url, p->counter_text, p->direction);
                        g_object_unref(tex);
                    }
                }
            } else if (err) {
                g_error_free(err);
            }
        }
    }
    g_free(p->bytes);
    g_free(p->jump_url);
    g_free(p->counter_text);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_set_background_bytes(const unsigned char *data, int len) {
    if (!data || len <= 0) return;
    ImgPayload *p = g_new0(ImgPayload, 1);
    p->bytes = g_memdup2(data, (gsize)len);
    p->len = len;
    p->is_bg = 1;
    g_idle_add(apply_img_idle, p);
}

void gtk_ui_set_client_icon_bytes(const unsigned char *data, int len) {
    if (!data || len <= 0) return;
    ImgPayload *p = g_new0(ImgPayload, 1);
    p->bytes = g_memdup2(data, (gsize)len);
    p->len = len;
    p->is_bg = 2;
    g_idle_add(apply_img_idle, p);
}

void gtk_ui_set_banner_bytes(int idx, const unsigned char *data, int len, const char *jump_url, const char *counter_text, int direction) {
    if (!data || len <= 0) return;
    ImgPayload *p = g_new0(ImgPayload, 1);
    p->bytes = g_memdup2(data, (gsize)len);
    p->len = len;
    p->is_bg = 0;
    p->banner_idx = idx;
    p->jump_url = dup_str(jump_url);
    p->counter_text = dup_str(counter_text);
    p->direction = direction;
    g_idle_add(apply_img_idle, p);
}

int gtk_ui_show_cached_banner(int idx, const char *jump_url, const char *counter_text, int direction) {
    if (idx < 0 || idx >= 16 || !g_atomic_int_get(&G.banner_cached[idx])) return 0;
    ImgPayload *p = g_new0(ImgPayload, 1);
    p->bytes = NULL;
    p->len = 0;
    p->is_bg = 0;
    p->banner_idx = idx;
    p->jump_url = dup_str(jump_url);
    p->counter_text = dup_str(counter_text);
    p->direction = direction;
    g_idle_add(apply_img_idle, p);
    return 1;
}

static gboolean clear_banner_cache_idle(gpointer data) {
    (void)data;
    for (int i = 0; i < 16; i++) {
        g_atomic_int_set(&G.banner_cached[i], 0);
        if (G.banner_cache[i]) {
            g_object_unref(G.banner_cache[i]);
            G.banner_cache[i] = NULL;
        }
    }
    return G_SOURCE_REMOVE;
}

void gtk_ui_clear_banner_cache(void) {
    g_idle_add(clear_banner_cache_idle, NULL);
}

int gtk_ui_is_console_open(void) {
    return g_atomic_int_get(&G.console_open) ? 1 : 0;
}

static gboolean apply_news_idle(gpointer data) {
    char *raw = (char *)data;
    if (G.window && raw) {
        clear_box(G.news_tabs_box);
        clear_box(G.news_list_box);

        char **sections = g_strsplit(raw, "\x1e", 2);
        if (sections[0]) {
            char **tabs = g_strsplit(sections[0], "\x1d", -1);
            for (int i = 0; tabs[i] && tabs[i][0]; i++) {
                char **f = g_strsplit(tabs[i], "\x1f", 2);
                if (f[0]) {
                    GtkWidget *btn = gtk_button_new_with_label(f[0]);
                    gtk_widget_add_css_class(btn, "news-tab");
                    if (f[1] && strcmp(f[1], "1") == 0) gtk_widget_add_css_class(btn, "active");
                    g_signal_connect(btn, "clicked", G_CALLBACK(on_news_tab), GINT_TO_POINTER(i));
                    gtk_box_append(GTK_BOX(G.news_tabs_box), btn);
                }
                g_strfreev(f);
            }
            g_strfreev(tabs);
        }
        int added = 0;
        if (sections[0] && sections[1]) {
            char **rows = g_strsplit(sections[1], "\x1d", -1);
            for (int i = 0; rows[i] && rows[i][0]; i++) {
                char **f = g_strsplit(rows[i], "\x1f", 3);
                if (f[0]) {
                    GtkWidget *btn = gtk_button_new();
                    gtk_widget_add_css_class(btn, "news-row");
                    GtkWidget *hb = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
                    GtkWidget *tl = gtk_label_new(f[0]);
                    gtk_label_set_ellipsize(GTK_LABEL(tl), PANGO_ELLIPSIZE_END);
                    gtk_widget_set_hexpand(tl, TRUE);
                    gtk_widget_set_halign(tl, GTK_ALIGN_START);
                    gtk_box_append(GTK_BOX(hb), tl);
                    if (f[1]) {
                        GtkWidget *dl = gtk_label_new(f[1]);
                        gtk_widget_add_css_class(dl, "news-date");
                        gtk_box_append(GTK_BOX(hb), dl);
                    }
                    gtk_button_set_child(GTK_BUTTON(btn), hb);
                    if (f[1] && f[2] && f[2][0]) {
                        char *uc = g_strdup(f[2]);
                        g_signal_connect_data(btn, "clicked", G_CALLBACK(on_url_btn), uc, free_closure_data, 0);
                    }
                    gtk_box_append(GTK_BOX(G.news_list_box), btn);
                    added++;
                }
                g_strfreev(f);
            }
            g_strfreev(rows);
        }
        if (added == 0) {
            GtkWidget *e = gtk_label_new(lang_or(L.no_news, "No official announcements yet."));
            gtk_widget_add_css_class(e, "news-date");
            gtk_widget_set_halign(e, GTK_ALIGN_START);
            gtk_box_append(GTK_BOX(G.news_list_box), e);
        }
        g_strfreev(sections);
    }
    g_free(raw);
    return G_SOURCE_REMOVE;
}

void gtk_ui_set_news_json(const char *encoded) {
    g_idle_add(apply_news_idle, dup_str(encoded));
}

static gboolean apply_social_idle(gpointer data) {
    char *raw = (char *)data;
    if (G.window && raw) {
        clear_box(G.social_rail);
        char **items = g_strsplit(raw, "\x1d", -1);
        int count = 0;
        for (int i = 0; items[i] && items[i][0]; i++) {
            char **f = g_strsplit(items[i], "\x1f", 2);
            if (f[0] && f[1] && f[1][0]) {
                GtkWidget *btn = gtk_button_new_with_label(f[0]);
                gtk_widget_add_css_class(btn, "social-btn");
                char *uc = g_strdup(f[1]);
                g_signal_connect_data(btn, "clicked", G_CALLBACK(on_url_btn), uc, free_closure_data, 0);
                gtk_box_append(GTK_BOX(G.social_rail), btn);
                count++;
            }
            g_strfreev(f);
        }
        g_strfreev(items);
        gtk_widget_set_visible(G.social_rail, count > 0);
    }
    g_free(raw);
    return G_SOURCE_REMOVE;
}

void gtk_ui_set_social_json(const char *encoded) {
    g_idle_add(apply_social_idle, dup_str(encoded));
}

static gboolean apply_console_idle(gpointer data) {
    char *text = (char *)data;
    if (G.console_view) {
        GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(G.console_view));
        gtk_text_buffer_set_text(buf, text ? text : "", -1);
    }
    g_free(text);
    return G_SOURCE_REMOVE;
}

void gtk_ui_set_console_text(const char *text) {
    g_idle_add(apply_console_idle, dup_str(text));
}

static gboolean apply_error_idle(gpointer data) {
    char *msg = (char *)data;
    if (G.window && msg && msg[0]) {
        gtk_widget_remove_css_class(G.toast_box, "update");
        gtk_widget_add_css_class(G.toast_box, "err");
        gtk_label_set_text(GTK_LABEL(G.toast_tag), "ALERT");
        gtk_label_set_text(GTK_LABEL(G.toast_lbl), msg);
        if (G.toast_action_btn) gtk_widget_set_visible(G.toast_action_btn, FALSE);
        gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), TRUE);
    }
    g_free(msg);
    return G_SOURCE_REMOVE;
}

void gtk_ui_show_toast_error(const char *msg) {
    g_idle_add(apply_error_idle, dup_str(msg));
}

typedef struct {
    char *msg;
    char *action_label;
} ToastNoticePayload;

static gboolean apply_notice_idle(gpointer data) {
    ToastNoticePayload *p = (ToastNoticePayload *)data;
    if (G.window && p->msg && p->msg[0]) {
        int has_action = (p->action_label && p->action_label[0]) ? 1 : 0;
        g_free(G.last_toast_text);
        G.last_toast_text = g_strdup(p->msg);
        gtk_widget_remove_css_class(G.toast_box, "err");
        if (has_action) {
            gtk_widget_add_css_class(G.toast_box, "update");
            gtk_label_set_text(GTK_LABEL(G.toast_tag), "UPDATE");
        } else {
            gtk_widget_remove_css_class(G.toast_box, "update");
            gtk_label_set_text(GTK_LABEL(G.toast_tag), "NOTICE");
        }
        gtk_label_set_text(GTK_LABEL(G.toast_lbl), p->msg);
        if (G.toast_action_btn) {
            if (has_action) {
                gtk_button_set_label(GTK_BUTTON(G.toast_action_btn), p->action_label);
                gtk_widget_set_visible(G.toast_action_btn, TRUE);
            } else {
                gtk_widget_set_visible(G.toast_action_btn, FALSE);
            }
        }
        gtk_revealer_set_reveal_child(GTK_REVEALER(G.toast_revealer), TRUE);
    }
    g_free(p->msg);
    g_free(p->action_label);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_show_toast_notice(const char *msg, const char *action_label) {
    ToastNoticePayload *p = g_new0(ToastNoticePayload, 1);
    p->msg = dup_str(msg);
    p->action_label = dup_str(action_label);
    g_idle_add(apply_notice_idle, p);
}

static gboolean apply_lang_labels_idle(gpointer data) {
    UiLangCache *next = (UiLangCache *)data;
    free_lang_cache(&L);
    L = *next;
    g_free(next);

    if (G.window) {
        char *badge = g_strdup_printf("🌐 %s", lang_or(L.lang_badge, "EN"));
        gtk_menu_button_set_label(GTK_MENU_BUTTON(G.btn_lang), badge);
        g_free(badge);

        gtk_button_set_label(GTK_BUTTON(G.btn_console), lang_or(L.console_btn, "Console"));
        gtk_button_set_label(GTK_BUTTON(G.btn_settings), lang_or(L.settings_btn, "Settings"));
        gtk_button_set_label(GTK_BUTTON(G.btn_change_dir), lang_or(L.change_folder_btn, "Change Folder"));
        gtk_button_set_label(GTK_BUTTON(G.btn_pause), lang_or(L.pause_btn, "Pause"));
        gtk_button_set_label(GTK_BUTTON(G.menu_refresh), lang_or(L.check_updates, "Check Updates"));
        gtk_button_set_label(GTK_BUTTON(G.menu_repair), lang_or(L.verify_repair, "Verify & Repair (CRC64)"));
        gtk_button_set_label(GTK_BUTTON(G.menu_open_dir), lang_or(L.open_game_folder, "Open Game Folder"));
        gtk_button_set_label(GTK_BUTTON(G.menu_uninstall), lang_or(L.uninstall_game, "Uninstall Game"));
        gtk_label_set_text(GTK_LABEL(G.runner_warn_lbl), lang_or(L.runner_warn,
            "No Wine / Proton detected — you can still download & update game files now."));
    }
    return G_SOURCE_REMOVE;
}

void gtk_ui_apply_lang_labels(const UiLangLabels *labels) {
    if (!labels) return;
    UiLangCache *p = g_new0(UiLangCache, 1);
    p->lang_badge = dup_str(labels->lang_badge);
    p->console_btn = dup_str(labels->console_btn);
    p->settings_btn = dup_str(labels->settings_btn);
    p->change_folder_btn = dup_str(labels->change_folder_btn);
    p->pause_btn = dup_str(labels->pause_btn);
    p->check_updates = dup_str(labels->check_updates);
    p->verify_repair = dup_str(labels->verify_repair);
    p->open_game_folder = dup_str(labels->open_game_folder);
    p->uninstall_game = dup_str(labels->uninstall_game);
    p->runner_warn = dup_str(labels->runner_warn);
    p->no_news = dup_str(labels->no_news);
    p->logs_hint = dup_str(labels->logs_hint);
    p->save_log_btn = dup_str(labels->save_log_btn);
    p->open_logs_dir_btn = dup_str(labels->open_logs_dir_btn);
    p->uninstall_title = dup_str(labels->uninstall_title);
    p->uninstall_detail = dup_str(labels->uninstall_detail);
    p->cancel_btn = dup_str(labels->cancel_btn);
    p->save_btn = dup_str(labels->save_btn);
    p->settings_title = dup_str(labels->settings_title);
    p->game_dir_label = dup_str(labels->game_dir_label);
    p->runner_label = dup_str(labels->runner_label);
    p->custom_runner_label = dup_str(labels->custom_runner_label);
    p->prefix_label = dup_str(labels->prefix_label);
    p->window_mode_label = dup_str(labels->window_mode_label);
    p->win_mode_direct = dup_str(labels->win_mode_direct);
    p->win_mode_virt = dup_str(labels->win_mode_virt);
    p->virt_res_label = dup_str(labels->virt_res_label);
    p->toggle_wayland_title = dup_str(labels->toggle_wayland_title);
    p->toggle_wayland_sub = dup_str(labels->toggle_wayland_sub);
    p->toggle_perf_title = dup_str(labels->toggle_perf_title);
    p->toggle_perf_sub = dup_str(labels->toggle_perf_sub);
    p->toggle_gamemode_sub = dup_str(labels->toggle_gamemode_sub);
    p->toggle_mangohud_sub = dup_str(labels->toggle_mangohud_sub);
    p->toggle_exp_title = dup_str(labels->toggle_exp_title);
    p->toggle_exp_sub = dup_str(labels->toggle_exp_sub);
    p->parallel_label = dup_str(labels->parallel_label);
    p->proxy_label = dup_str(labels->proxy_label);
    p->extra_env_label = dup_str(labels->extra_env_label);
    p->pick_folder_title = dup_str(labels->pick_folder_title);
    p->save_log_title = dup_str(labels->save_log_title);
    g_idle_add(apply_lang_labels_idle, p);
}

// === FIRST-RUN LANGUAGE PICKER MODAL ===
static gboolean on_lang_picker_close(GtkWindow *w, gpointer u) {
    (void)w; (void)u;
    G.lang_picker_win = NULL;
    if (!G.lang_picker_chosen) {
        G.lang_picker_chosen = 1;
        goOnSelectLanguage((char *)"en");
    }
    return FALSE;
}

static void on_lang_picker_pick(GtkButton *b, gpointer u) {
    (void)b;
    const char *code = (const char *)u;
    G.lang_picker_chosen = 1;
    if (code && code[0]) goOnSelectLanguage((char *)code);
    if (G.lang_picker_win) {
        GtkWidget *w = G.lang_picker_win;
        G.lang_picker_win = NULL;
        gtk_window_close(GTK_WINDOW(w));
    }
}

static gboolean open_lang_picker_idle(gpointer data) {
    (void)data;
    if (!G.window) return G_SOURCE_REMOVE;
    if (G.lang_picker_win) {
        gtk_window_present(GTK_WINDOW(G.lang_picker_win));
        return G_SOURCE_REMOVE;
    }

    G.lang_picker_chosen = 0;
    GtkWidget *win = gtk_window_new();
    gtk_window_set_title(GTK_WINDOW(win), "Select Language — Archknights");
    gtk_window_set_default_size(GTK_WINDOW(win), 420, 410);
    gtk_window_set_resizable(GTK_WINDOW(win), FALSE);
    gtk_window_set_modal(GTK_WINDOW(win), TRUE);
    gtk_window_set_transient_for(GTK_WINDOW(win), GTK_WINDOW(G.window));
    gtk_widget_add_css_class(win, "dialog-win");
    g_signal_connect(win, "close-request", G_CALLBACK(on_lang_picker_close), NULL);
    G.lang_picker_win = win;

    GtkWidget *vb = gtk_box_new(GTK_ORIENTATION_VERTICAL, 10);
    gtk_widget_set_margin_top(vb, 22);
    gtk_widget_set_margin_bottom(vb, 22);
    gtk_widget_set_margin_start(vb, 24);
    gtk_widget_set_margin_end(vb, 24);

    GtkWidget *hdr = gtk_label_new("ARKNIGHTS EN");
    gtk_widget_add_css_class(hdr, "wordmark");
    gtk_widget_set_halign(hdr, GTK_ALIGN_CENTER);

    GtkWidget *sub = gtk_label_new("Choose Your Language / Pilih Bahasa\n言語を選択 / 选择语言 / 언어 선택");
    gtk_widget_add_css_class(sub, "field-lbl");
    gtk_label_set_justify(GTK_LABEL(sub), GTK_JUSTIFY_CENTER);
    gtk_widget_set_halign(sub, GTK_ALIGN_CENTER);
    gtk_widget_set_margin_bottom(sub, 8);

    gtk_box_append(GTK_BOX(vb), hdr);
    gtk_box_append(GTK_BOX(vb), sub);

    static const struct { const char *code; const char *label; } PICK_OPTS[] = {
        {"en", "English"},
        {"id", "Bahasa Indonesia"},
        {"ja", "日本語  (Japanese)"},
        {"zh", "简体中文  (Simplified Chinese)"},
        {"ko", "한국어  (Korean)"},
    };
    for (int i = 0; i < 5; i++) {
        GtkWidget *btn = gtk_button_new_with_label(PICK_OPTS[i].label);
        gtk_widget_add_css_class(btn, "lang-picker-btn");
        gtk_widget_set_hexpand(btn, TRUE);
        g_signal_connect(btn, "clicked", G_CALLBACK(on_lang_picker_pick), (gpointer)PICK_OPTS[i].code);
        gtk_box_append(GTK_BOX(vb), btn);
    }

    gtk_window_set_child(GTK_WINDOW(win), vb);
    gtk_window_present(GTK_WINDOW(win));
    return G_SOURCE_REMOVE;
}

void gtk_ui_open_language_picker(void) {
    g_idle_add(open_lang_picker_idle, NULL);
}

// === SETTINGS DIALOG ===
static const char *WINFIX_IDS[] = {"off", "virtual_desktop"};
static const int WINFIX_COUNT = 2;

typedef struct {
    GtkWidget *win;
    GtkWidget *entry_game_dir;
    GtkWidget *dropdown_runner;
    GtkWidget *entry_custom_runner;
    GtkWidget *entry_prefix;
    GtkWidget *dropdown_winfix;
    GtkWidget *entry_resolution;
    GtkWidget *sw_gs_fs;
    GtkWidget *sw_perf;
    GtkWidget *sw_gamemode;
    GtkWidget *sw_mangohud;
    GtkWidget *sw_experimental;
    GtkWidget *spin_conc;
    GtkWidget *entry_proxy;
    GtkWidget *tv_env;
    char **runner_ids;
    int runner_count;
} SettingsDialogCtx;

typedef struct {
    char *game_dir;
    char *runner_id;
    char *custom_runner_cmd;
    char *wine_prefix;
    int use_gamemode;
    int use_mangohud;
    char *window_fix_mode;
    char *window_resolution;
    int gamescope_fs;
    int perf_preset;
    int update_experimental;
    int max_concurrency;
    char *proxy_url;
    char *extra_env_text;
    char *runners_encoded;
} SettingsOpenPayload;

static void on_settings_folder_picked(GObject *src, GAsyncResult *res, gpointer user_data) {
    GtkEntry *entry = GTK_ENTRY(user_data);
    GFile *file = gtk_file_dialog_select_folder_finish(GTK_FILE_DIALOG(src), res, NULL);
    if (file) {
        char *path = g_file_get_path(file);
        if (path) {
            gtk_editable_set_text(GTK_EDITABLE(entry), path);
            g_free(path);
        }
        g_object_unref(file);
    }
}

static void on_browse_folder(GtkButton *b, gpointer user_data) {
    (void)b;
    GtkFileDialog *fd = gtk_file_dialog_new();
    gtk_file_dialog_set_title(fd, "Pilih Folder / Select Directory");
    gtk_file_dialog_select_folder(fd, GTK_WINDOW(G.settings_win ? G.settings_win : G.window), NULL, on_settings_folder_picked, user_data);
    g_object_unref(fd);
}

static gboolean on_settings_close(GtkWindow *w, gpointer u) {
    (void)w;
    SettingsDialogCtx *ctx = (SettingsDialogCtx *)u;
    G.settings_win = NULL;
    if (ctx) {
        for (int i = 0; i < ctx->runner_count; i++) g_free(ctx->runner_ids[i]);
        g_free(ctx->runner_ids);
        g_free(ctx);
    }
    return FALSE;
}

static void on_settings_cancel(GtkButton *b, gpointer u) {
    (void)b;
    gtk_window_close(GTK_WINDOW(((SettingsDialogCtx *)u)->win));
}

static void on_settings_save(GtkButton *b, gpointer u) {
    (void)b;
    SettingsDialogCtx *ctx = (SettingsDialogCtx *)u;
    const char *game_dir = gtk_editable_get_text(GTK_EDITABLE(ctx->entry_game_dir));
    guint sel = gtk_drop_down_get_selected(GTK_DROP_DOWN(ctx->dropdown_runner));
    const char *runner_id = (sel < (guint)ctx->runner_count) ? ctx->runner_ids[sel] : "auto";
    const char *custom_cmd = gtk_editable_get_text(GTK_EDITABLE(ctx->entry_custom_runner));
    const char *prefix = gtk_editable_get_text(GTK_EDITABLE(ctx->entry_prefix));
    int gm = gtk_switch_get_active(GTK_SWITCH(ctx->sw_gamemode)) ? 1 : 0;
    int mh = gtk_switch_get_active(GTK_SWITCH(ctx->sw_mangohud)) ? 1 : 0;
    guint wf_sel = gtk_drop_down_get_selected(GTK_DROP_DOWN(ctx->dropdown_winfix));
    const char *wf_mode = (wf_sel < (guint)WINFIX_COUNT) ? WINFIX_IDS[wf_sel] : "off";
    const char *win_res = gtk_editable_get_text(GTK_EDITABLE(ctx->entry_resolution));
    int gs_fs = gtk_switch_get_active(GTK_SWITCH(ctx->sw_gs_fs)) ? 1 : 0;
    int perf = gtk_switch_get_active(GTK_SWITCH(ctx->sw_perf)) ? 1 : 0;
    int exp_ch = gtk_switch_get_active(GTK_SWITCH(ctx->sw_experimental)) ? 1 : 0;
    int conc = gtk_spin_button_get_value_as_int(GTK_SPIN_BUTTON(ctx->spin_conc));
    const char *proxy = gtk_editable_get_text(GTK_EDITABLE(ctx->entry_proxy));

    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(ctx->tv_env));
    GtkTextIter start, end;
    gtk_text_buffer_get_bounds(buf, &start, &end);
    char *env_txt = gtk_text_buffer_get_text(buf, &start, &end, FALSE);

    goOnSaveSettings((char *)game_dir, (char *)runner_id, (char *)custom_cmd, (char *)prefix, gm, mh, (char *)wf_mode, (char *)win_res, gs_fs, perf, exp_ch, conc, (char *)proxy, env_txt);
    g_free(env_txt);
    gtk_window_close(GTK_WINDOW(ctx->win));
}

static GtkWidget *make_field(const char *label, GtkWidget *w) {
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 4);
    GtkWidget *l = gtk_label_new(label);
    gtk_widget_set_halign(l, GTK_ALIGN_START);
    gtk_widget_add_css_class(l, "field-lbl");
    gtk_box_append(GTK_BOX(box), l);
    gtk_box_append(GTK_BOX(box), w);
    return box;
}

static GtkWidget *make_toggle_row(const char *title, const char *subtitle, GtkWidget *sw) {
    GtkWidget *row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 14);
    gtk_widget_add_css_class(row, "toggle-row");
    gtk_widget_set_hexpand(row, TRUE);

    GtkWidget *txt = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    gtk_widget_set_hexpand(txt, TRUE);
    gtk_widget_set_valign(txt, GTK_ALIGN_CENTER);

    GtkWidget *tl = gtk_label_new(title);
    gtk_widget_add_css_class(tl, "toggle-title");
    gtk_widget_set_halign(tl, GTK_ALIGN_START);
    gtk_box_append(GTK_BOX(txt), tl);

    if (subtitle && subtitle[0]) {
        GtkWidget *sl = gtk_label_new(subtitle);
        gtk_widget_add_css_class(sl, "toggle-sub");
        gtk_widget_set_halign(sl, GTK_ALIGN_START);
        gtk_label_set_wrap(GTK_LABEL(sl), TRUE);
        gtk_label_set_xalign(GTK_LABEL(sl), 0.0f);
        gtk_box_append(GTK_BOX(txt), sl);
    }

    gtk_widget_add_css_class(sw, "clean-sw");
    gtk_widget_set_halign(sw, GTK_ALIGN_END);
    gtk_widget_set_valign(sw, GTK_ALIGN_CENTER);
    gtk_widget_set_hexpand(sw, FALSE);
    gtk_widget_set_vexpand(sw, FALSE);

    gtk_box_append(GTK_BOX(row), txt);
    gtk_box_append(GTK_BOX(row), sw);
    return row;
}

static gboolean open_settings_idle(gpointer data) {
    SettingsOpenPayload *p = (SettingsOpenPayload *)data;
    if (G.settings_win) {
        gtk_window_present(GTK_WINDOW(G.settings_win));
        goto cleanup;
    }

    SettingsDialogCtx *ctx = g_new0(SettingsDialogCtx, 1);
    GtkWidget *win = gtk_window_new();
    gtk_window_set_title(GTK_WINDOW(win), lang_or(L.settings_title, "Settings — Arknights Linux Client"));
    gtk_window_set_default_size(GTK_WINDOW(win), 620, 720);
    gtk_window_set_modal(GTK_WINDOW(win), TRUE);
    gtk_window_set_transient_for(GTK_WINDOW(win), GTK_WINDOW(G.window));
    gtk_widget_add_css_class(win, "dialog-win");
    ctx->win = win;
    G.settings_win = win;
    g_signal_connect(win, "close-request", G_CALLBACK(on_settings_close), ctx);

    GtkWidget *scroll = gtk_scrolled_window_new();
    GtkWidget *vb = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12);
    gtk_widget_set_margin_top(vb, 18);
    gtk_widget_set_margin_bottom(vb, 18);
    gtk_widget_set_margin_start(vb, 20);
    gtk_widget_set_margin_end(vb, 20);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(scroll), vb);

    // Custom Download / Install Directory
    GtkWidget *dir_row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    ctx->entry_game_dir = gtk_entry_new();
    gtk_editable_set_text(GTK_EDITABLE(ctx->entry_game_dir), p->game_dir);
    gtk_widget_set_hexpand(ctx->entry_game_dir, TRUE);
    GtkWidget *b1 = gtk_button_new_with_label("Browse...");
    gtk_widget_add_css_class(b1, "hdr-btn");
    g_signal_connect(b1, "clicked", G_CALLBACK(on_browse_folder), ctx->entry_game_dir);
    gtk_box_append(GTK_BOX(dir_row), ctx->entry_game_dir);
    gtk_box_append(GTK_BOX(dir_row), b1);
    gtk_box_append(GTK_BOX(vb), make_field(
        lang_or(L.game_dir_label, "Custom Download / Install Directory (any writable drive/path)"),
        dir_row
    ));

    // Runner Dropdown
    GtkStringList *sl = gtk_string_list_new(NULL);
    char **r_items = g_strsplit(p->runners_encoded, "\x1d", -1);
    int r_count = 0;
    for (int i = 0; r_items[i] && r_items[i][0]; i++) r_count++;
    ctx->runner_ids = g_new0(char *, r_count + 1);
    guint sel_idx = 0;
    for (int i = 0; i < r_count; i++) {
        char **f = g_strsplit(r_items[i], "\x1f", 2);
        if (f[0] && f[1]) {
            ctx->runner_ids[ctx->runner_count] = g_strdup(f[0]);
            gtk_string_list_append(sl, f[1]);
            if (strcmp(f[0], p->runner_id) == 0) sel_idx = (guint)ctx->runner_count;
            ctx->runner_count++;
        }
        g_strfreev(f);
    }
    g_strfreev(r_items);

    ctx->dropdown_runner = gtk_drop_down_new(G_LIST_MODEL(sl), NULL);
    gtk_drop_down_set_selected(GTK_DROP_DOWN(ctx->dropdown_runner), sel_idx);
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.runner_label, "Linux Compatibility Runner (Wine / Proton / UMU)"), ctx->dropdown_runner));

    ctx->entry_custom_runner = gtk_entry_new();
    gtk_editable_set_text(GTK_EDITABLE(ctx->entry_custom_runner), p->custom_runner_cmd);
    gtk_entry_set_placeholder_text(GTK_ENTRY(ctx->entry_custom_runner), "/usr/bin/wine64 or umu-run");
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.custom_runner_label, "Custom Runner Command"), ctx->entry_custom_runner));

    GtkWidget *pref_row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    ctx->entry_prefix = gtk_entry_new();
    gtk_editable_set_text(GTK_EDITABLE(ctx->entry_prefix), p->wine_prefix);
    gtk_widget_set_hexpand(ctx->entry_prefix, TRUE);
    GtkWidget *b2 = gtk_button_new_with_label("Browse...");
    gtk_widget_add_css_class(b2, "hdr-btn");
    g_signal_connect(b2, "clicked", G_CALLBACK(on_browse_folder), ctx->entry_prefix);
    gtk_box_append(GTK_BOX(pref_row), ctx->entry_prefix);
    gtk_box_append(GTK_BOX(pref_row), b2);
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.prefix_label, "WINEPREFIX / Proton Prefix Path"), pref_row));

    // Window Mode (Direct Native Window vs Wine Virtual Desktop)
    GtkStringList *wf_list = gtk_string_list_new(NULL);
    gtk_string_list_append(wf_list, lang_or(L.win_mode_direct, "Direct Native Window (No Gamescope)"));
    gtk_string_list_append(wf_list, lang_or(L.win_mode_virt, "Wine Virtual Desktop (Keeps News Form inside)"));
    guint wf_idx = 0;
    for (int i = 0; i < WINFIX_COUNT; i++) {
        if (strcmp(WINFIX_IDS[i], p->window_fix_mode) == 0) wf_idx = (guint)i;
    }
    ctx->dropdown_winfix = gtk_drop_down_new(G_LIST_MODEL(wf_list), NULL);
    gtk_drop_down_set_selected(GTK_DROP_DOWN(ctx->dropdown_winfix), wf_idx);
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.window_mode_label, "Game Window Mode"), ctx->dropdown_winfix));

    // Virtual Desktop Resolution (clean full-width input)
    ctx->entry_resolution = gtk_entry_new();
    gtk_editable_set_text(GTK_EDITABLE(ctx->entry_resolution), p->window_resolution);
    gtk_entry_set_placeholder_text(GTK_ENTRY(ctx->entry_resolution), "1920x1080");
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.virt_res_label, "Virtual Desktop Resolution"), ctx->entry_resolution));

    // Clean, Un-Stretched Toggle Switches Card
    GtkWidget *toggle_group = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
    gtk_widget_add_css_class(toggle_group, "toggle-group");

    ctx->sw_gs_fs = gtk_switch_new();
    gtk_switch_set_active(GTK_SWITCH(ctx->sw_gs_fs), p->gamescope_fs ? TRUE : FALSE);
    gtk_box_append(GTK_BOX(toggle_group), make_toggle_row(
        lang_or(L.toggle_wayland_title, "Proton Wayland"),
        lang_or(L.toggle_wayland_sub, "Use native Wayland driver in Proton (off = XWayland, more stable)"),
        ctx->sw_gs_fs
    ));

    ctx->sw_perf = gtk_switch_new();
    gtk_switch_set_active(GTK_SWITCH(ctx->sw_perf), p->perf_preset ? TRUE : FALSE);
    gtk_box_append(GTK_BOX(toggle_group), make_toggle_row(
        lang_or(L.toggle_perf_title, "Performance Preset (NTSYNC / DXVK / NetGuard)"),
        lang_or(L.toggle_perf_sub, "Enable low-latency DXVK, shader cache & network stability"),
        ctx->sw_perf
    ));

    ctx->sw_gamemode = gtk_switch_new();
    gtk_switch_set_active(GTK_SWITCH(ctx->sw_gamemode), p->use_gamemode ? TRUE : FALSE);
    gtk_box_append(GTK_BOX(toggle_group), make_toggle_row(
        "GameMode",
        lang_or(L.toggle_gamemode_sub, "Boost CPU governor & I/O priority while playing"),
        ctx->sw_gamemode
    ));

    ctx->sw_mangohud = gtk_switch_new();
    gtk_switch_set_active(GTK_SWITCH(ctx->sw_mangohud), p->use_mangohud ? TRUE : FALSE);
    gtk_box_append(GTK_BOX(toggle_group), make_toggle_row(
        "MangoHud",
        lang_or(L.toggle_mangohud_sub, "Show live FPS / frame-time overlay in game"),
        ctx->sw_mangohud
    ));

    ctx->sw_experimental = gtk_switch_new();
    gtk_switch_set_active(GTK_SWITCH(ctx->sw_experimental), p->update_experimental ? TRUE : FALSE);
    gtk_box_append(GTK_BOX(toggle_group), make_toggle_row(
        lang_or(L.toggle_exp_title, "Experimental Update Channel"),
        lang_or(L.toggle_exp_sub, "Receive early pre-release builds (off = Stable public releases only)"),
        ctx->sw_experimental
    ));

    gtk_box_append(GTK_BOX(vb), toggle_group);

    GtkWidget *net = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    ctx->spin_conc = gtk_spin_button_new_with_range(1, 16, 1);
    gtk_spin_button_set_value(GTK_SPIN_BUTTON(ctx->spin_conc), p->max_concurrency > 0 ? p->max_concurrency : 8);
    ctx->entry_proxy = gtk_entry_new();
    gtk_editable_set_text(GTK_EDITABLE(ctx->entry_proxy), p->proxy_url);
    gtk_entry_set_placeholder_text(GTK_ENTRY(ctx->entry_proxy), "http://127.0.0.1:7890");
    gtk_widget_set_hexpand(ctx->entry_proxy, TRUE);
    gtk_box_append(GTK_BOX(net), make_field(lang_or(L.parallel_label, "Parallel Connections"), ctx->spin_conc));
    gtk_box_append(GTK_BOX(net), make_field(lang_or(L.proxy_label, "HTTP/HTTPS Proxy (optional)"), ctx->entry_proxy));
    gtk_box_append(GTK_BOX(vb), net);

    GtkWidget *env_sc = gtk_scrolled_window_new();
    gtk_widget_set_size_request(env_sc, -1, 74);
    ctx->tv_env = gtk_text_view_new();
    gtk_widget_add_css_class(ctx->tv_env, "console-view");
    gtk_text_buffer_set_text(gtk_text_view_get_buffer(GTK_TEXT_VIEW(ctx->tv_env)), p->extra_env_text, -1);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(env_sc), ctx->tv_env);
    gtk_box_append(GTK_BOX(vb), make_field(lang_or(L.extra_env_label, "Extra Environment Variables (KEY=VALUE)"), env_sc));

    GtkWidget *btns = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_set_halign(btns, GTK_ALIGN_END);
    GtkWidget *bc = gtk_button_new_with_label(lang_or(L.cancel_btn, "Cancel"));
    gtk_widget_add_css_class(bc, "hdr-btn");
    g_signal_connect(bc, "clicked", G_CALLBACK(on_settings_cancel), ctx);
    GtkWidget *bs = gtk_button_new_with_label(lang_or(L.save_btn, "Save"));
    gtk_widget_add_css_class(bs, "cta-hero");
    g_signal_connect(bs, "clicked", G_CALLBACK(on_settings_save), ctx);
    gtk_box_append(GTK_BOX(btns), bc);
    gtk_box_append(GTK_BOX(btns), bs);
    gtk_box_append(GTK_BOX(vb), btns);

    gtk_window_set_child(GTK_WINDOW(win), scroll);
    gtk_window_present(GTK_WINDOW(win));

cleanup:
    g_free(p->game_dir);
    g_free(p->runner_id);
    g_free(p->custom_runner_cmd);
    g_free(p->wine_prefix);
    g_free(p->window_fix_mode);
    g_free(p->window_resolution);
    g_free(p->proxy_url);
    g_free(p->extra_env_text);
    g_free(p->runners_encoded);
    g_free(p);
    return G_SOURCE_REMOVE;
}

void gtk_ui_open_settings_dialog(const UiSettingsData *d) {
    SettingsOpenPayload *p = g_new0(SettingsOpenPayload, 1);
    p->game_dir = dup_str(d->game_dir);
    p->runner_id = dup_str(d->runner_id);
    p->custom_runner_cmd = dup_str(d->custom_runner_cmd);
    p->wine_prefix = dup_str(d->wine_prefix);
    p->use_gamemode = d->use_gamemode;
    p->use_mangohud = d->use_mangohud;
    p->window_fix_mode = dup_str(d->window_fix_mode);
    p->window_resolution = dup_str(d->window_resolution);
    p->gamescope_fs = d->gamescope_fs;
    p->perf_preset = d->perf_preset;
    p->update_experimental = d->update_experimental;
    p->max_concurrency = d->max_concurrency;
    p->proxy_url = dup_str(d->proxy_url);
    p->extra_env_text = dup_str(d->extra_env_text);
    p->runners_encoded = dup_str(d->runners_json);
    g_idle_add(open_settings_idle, p);
}
