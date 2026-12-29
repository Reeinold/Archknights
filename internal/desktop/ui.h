#ifndef ARKNIGHTS_GTK_UI_H
#define ARKNIGHTS_GTK_UI_H

#include <stdint.h>

typedef struct {
    int server_online;
    const char *server_pill_text;
    const char *runner_pill_text;
    int runner_ok;
    const char *notice_text;
    const char *local_version;
    const char *server_version;
    const char *client_size;
    const char *disk_free;
    const char *game_dir;
    const char *primary_label;
    int primary_enabled;
    int primary_running;
    int show_pause;
    int show_runner_warning;
    const char *error_text;
} UiSnapshot;

typedef struct {
    int visible;
    double fraction;
    const char *message;
    const char *percent_text;
    const char *bytes_text;
    const char *speed_text;
    const char *eta_text;
    const char *files_text;
    const char *current_file;
} UiProgress;

typedef struct {
    const char *game_dir;
    const char *runner_id;
    const char *custom_runner_cmd;
    const char *wine_prefix;
    int use_gamemode;
    int use_mangohud;
    const char *window_fix_mode;
    const char *window_resolution;
    int gamescope_fs;
    int perf_preset;
    int update_experimental;
    int max_concurrency;
    const char *proxy_url;
    const char *extra_env_text;
    const char *runners_json;
} UiSettingsData;

typedef struct {
    const char *lang_badge;
    const char *console_btn;
    const char *settings_btn;
    const char *change_folder_btn;
    const char *pause_btn;
    const char *check_updates;
    const char *verify_repair;
    const char *open_game_folder;
    const char *uninstall_game;
    const char *runner_warn;
    const char *no_news;
    const char *logs_hint;
    const char *save_log_btn;
    const char *open_logs_dir_btn;
    const char *uninstall_title;
    const char *uninstall_detail;
    const char *cancel_btn;
    const char *save_btn;
    const char *settings_title;
    const char *game_dir_label;
    const char *runner_label;
    const char *custom_runner_label;
    const char *prefix_label;
    const char *window_mode_label;
    const char *win_mode_direct;
    const char *win_mode_virt;
    const char *virt_res_label;
    const char *toggle_wayland_title;
    const char *toggle_wayland_sub;
    const char *toggle_perf_title;
    const char *toggle_perf_sub;
    const char *toggle_gamemode_sub;
    const char *toggle_mangohud_sub;
    const char *toggle_exp_title;
    const char *toggle_exp_sub;
    const char *parallel_label;
    const char *proxy_label;
    const char *extra_env_label;
    const char *pick_folder_title;
    const char *save_log_title;
} UiLangLabels;

// Go callbacks invoked from GTK main thread
extern void goOnAppReady(void);
extern void goOnPrimaryClick(void);
extern void goOnPauseClick(void);
extern void goOnRefreshClick(void);
extern void goOnRepairClick(void);
extern void goOnUninstallConfirm(void);
extern void goOnSelectLanguage(char *lang_code);
extern void goOnRestartToUpdate(void);
extern void goOnOpenSettings(void);
extern void goOnSaveSettings(
    char *game_dir,
    char *runner_id,
    char *custom_runner_cmd,
    char *wine_prefix,
    int use_gamemode,
    int use_mangohud,
    char *window_fix_mode,
    char *window_resolution,
    int gamescope_fs,
    int perf_preset,
    int update_experimental,
    int max_concurrency,
    char *proxy_url,
    char *extra_env_text
);
extern void goOnQuickChangeGameDir(char *new_dir);
extern void goOnOpenGameFolder(void);
extern void goOnOpenLogsFolder(void);
extern void goOnSaveLogToFile(char *file_path, int tab);
extern void goOnOpenConsole(int tab);
extern void goOnOpenURL(char *url);
extern void goOnBannerNav(int delta);
extern void goOnNewsTabSelect(int index);
extern void goOnTrayRun(void);
extern void goOnTrayQuit(void);
extern void goOnTrayLog(char *msg);
extern void goOnWindowShown(void);

// Entrypoint (blocks until GTK window closes)
int gtk_ui_run(const char *app_title);

// Thread-safe UI update dispatchers
void gtk_ui_init_tray(const char *icon_name, const char *icon_theme_path, const unsigned char *argb24, const unsigned char *argb32, const unsigned char *argb64);
void gtk_ui_update_tray_labels(const char *run_label, const char *show_label, const char *quit_label);
void gtk_ui_show_window(void);
void gtk_ui_quit(void);
int gtk_ui_is_window_visible(void);
void gtk_ui_apply_snapshot(const UiSnapshot *snap);
void gtk_ui_apply_progress(const UiProgress *prog);
void gtk_ui_set_background_bytes(const unsigned char *data, int len);
void gtk_ui_set_client_icon_bytes(const unsigned char *data, int len);
void gtk_ui_set_banner_bytes(int idx, const unsigned char *data, int len, const char *jump_url, const char *counter_text, int direction);
int gtk_ui_show_cached_banner(int idx, const char *jump_url, const char *counter_text, int direction);
void gtk_ui_clear_banner_cache(void);
int gtk_ui_is_console_open(void);
void gtk_ui_set_news_json(const char *encoded);
void gtk_ui_set_social_json(const char *encoded);
void gtk_ui_set_console_text(const char *text);
void gtk_ui_open_settings_dialog(const UiSettingsData *data);
void gtk_ui_open_language_picker(void);
void gtk_ui_show_toast_error(const char *msg);
void gtk_ui_show_toast_notice(const char *msg, const char *action_label);
void gtk_ui_apply_lang_labels(const UiLangLabels *labels);

#endif
