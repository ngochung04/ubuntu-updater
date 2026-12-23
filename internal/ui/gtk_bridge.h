#ifndef UPDECK_GTK_BRIDGE_H
#define UPDECK_GTK_BRIDGE_H

#include <gtk/gtk.h>

GtkApplication *ui_app_new(const char *app_id);
int ui_app_run(GtkApplication *app);
void ui_app_connect_activate(GtkApplication *app, unsigned int cb_id);

void ui_load_css(const char *css);
void ui_idle_add(unsigned int cb_id);
void ui_timeout_add(unsigned int ms, unsigned int cb_id);
void ui_malloc_trim(void);

GtkWidget *ui_app_window_new(GtkApplication *app, const char *title, int w, int h);
GtkWidget *ui_modal_window_new(GtkWidget *parent, const char *title, int w, int h);
GtkWidget *ui_modal_window_new_resizable(GtkWidget *parent, const char *title, int w, int h);
void ui_window_set_titlebar(GtkWidget *win, GtkWidget *bar);
void ui_window_set_child(GtkWidget *win, GtkWidget *child);
void ui_window_present(GtkWidget *win);
void ui_window_close(GtkWidget *win);
void ui_window_connect_close_request(GtkWidget *win, unsigned int cb_id);
void ui_window_connect_shortcuts(GtkWidget *win, unsigned int cb_id);

GtkWidget *ui_header_bar_new(void);
void ui_header_bar_set_title_widget(GtkWidget *hb, GtkWidget *w);
void ui_header_bar_pack_start(GtkWidget *hb, GtkWidget *w);
void ui_header_bar_pack_end(GtkWidget *hb, GtkWidget *w);

GtkWidget *ui_box_new(int vertical, int spacing);
void ui_box_append(GtkWidget *box, GtkWidget *child);
void ui_box_clear(GtkWidget *box);

GtkWidget *ui_separator_new(int vertical);
GtkWidget *ui_icon_new(const char *icon_name, int pixel_size);

GtkWidget *ui_label_new(const char *text);
void ui_label_set_text(GtkWidget *lbl, const char *text);
void ui_label_set_ellipsize_end(GtkWidget *lbl);
void ui_label_set_xalign(GtkWidget *lbl, float xalign);
void ui_label_set_wrap(GtkWidget *lbl);

GtkWidget *ui_button_new(const char *label);
GtkWidget *ui_button_new_empty(void);
void ui_button_set_child(GtkWidget *btn, GtkWidget *child);
void ui_button_set_label(GtkWidget *btn, const char *label);
GtkWidget *ui_button_new_icon_label(const char *icon_name, const char *label);

GtkWidget *ui_check_button_new(void);
int ui_check_button_get_active(GtkWidget *cb);
void ui_check_button_set_active(GtkWidget *cb, int active);

GtkWidget *ui_search_entry_new(const char *placeholder);
GtkWidget *ui_entry_new(const char *placeholder);
GtkWidget *ui_password_entry_new(void);
const char *ui_editable_get_text(GtkWidget *w);
void ui_editable_set_text(GtkWidget *w, const char *text);

GtkWidget *ui_scrolled_window_new(int vexpand, int min_h);
void ui_scrolled_window_set_child(GtkWidget *sw, GtkWidget *child);
void ui_scrolled_window_set_no_hscroll(GtkWidget *sw);

GtkWidget *ui_progress_bar_new(void);
void ui_progress_bar_pulse(GtkWidget *pb);
void ui_progress_bar_set_fraction(GtkWidget *pb, double frac);

GtkWidget *ui_text_view_new_log(void);
GtkWidget *ui_text_view_new_editor(const char *initial_text);
void ui_text_view_set_text(GtkWidget *tv, const char *text);
char *ui_text_view_get_text(GtkWidget *tv);
void ui_free_str(char *s);
void ui_text_view_clear(GtkWidget *tv);
void ui_text_view_append_line(GtkWidget *tv, const char *line);
void ui_text_view_copy_all(GtkWidget *tv);

GtkWidget *ui_spinner_new(void);
void ui_spinner_set_running(GtkWidget *sp, int running);

void ui_widget_add_css_class(GtkWidget *w, const char *cls);
void ui_widget_remove_css_class(GtkWidget *w, const char *cls);
void ui_widget_set_sensitive(GtkWidget *w, int sensitive);
void ui_widget_set_visible(GtkWidget *w, int visible);
void ui_widget_set_hexpand(GtkWidget *w, int hexpand);
void ui_widget_set_vexpand(GtkWidget *w, int vexpand);
void ui_widget_set_halign(GtkWidget *w, int align);
void ui_widget_set_valign(GtkWidget *w, int align);
void ui_widget_set_size_request(GtkWidget *w, int width, int height);
void ui_widget_set_margins(GtkWidget *w, int start, int end, int top, int bottom);
void ui_widget_set_tooltip(GtkWidget *w, const char *tip);
void ui_widget_grab_focus(GtkWidget *w);

void ui_connect_signal(GtkWidget *w, const char *sig, unsigned int cb_id);

#endif
