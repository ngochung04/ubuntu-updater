#include "gtk_bridge.h"
#include <malloc.h>

extern void goSignalCallback(unsigned int id);
extern gboolean goCloseRequestCallback(unsigned int id);
extern gboolean goIdleCallback(unsigned int id);
extern gboolean goTimeoutCallback(unsigned int id);
extern gboolean goShortcutCallback(unsigned int id, int action);

static void on_void_signal(gpointer instance, gpointer data) {
    (void)instance;
    goSignalCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_close_request(GtkWindow *win, gpointer data) {
    (void)win;
    return goCloseRequestCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_idle_trampoline(gpointer data) {
    return goIdleCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_timeout_trampoline(gpointer data) {
    return goTimeoutCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_key_pressed(GtkEventControllerKey *ctrl, guint keyval, guint keycode, GdkModifierType state, gpointer data) {
    (void)ctrl;
    (void)keycode;
    int ctrl_mod = (state & GDK_CONTROL_MASK) != 0;
    if (ctrl_mod && (keyval == GDK_KEY_f || keyval == GDK_KEY_F)) {
        return goShortcutCallback(GPOINTER_TO_UINT(data), 1);
    }
    if ((ctrl_mod && (keyval == GDK_KEY_r || keyval == GDK_KEY_R)) || keyval == GDK_KEY_F5) {
        return goShortcutCallback(GPOINTER_TO_UINT(data), 2);
    }
    if (keyval == GDK_KEY_Escape) {
        return goShortcutCallback(GPOINTER_TO_UINT(data), 3);
    }
    return FALSE;
}

GtkApplication *ui_app_new(const char *app_id) {
    return gtk_application_new(app_id, G_APPLICATION_DEFAULT_FLAGS);
}

int ui_app_run(GtkApplication *app) {
    int status = g_application_run(G_APPLICATION(app), 0, NULL);
    g_object_unref(app);
    return status;
}

void ui_app_connect_activate(GtkApplication *app, unsigned int cb_id) {
    g_signal_connect(app, "activate", G_CALLBACK(on_void_signal), GUINT_TO_POINTER(cb_id));
}

void ui_load_css(const char *css) {
    GtkCssProvider *provider = gtk_css_provider_new();
    gtk_css_provider_load_from_string(provider, css);
    GdkDisplay *disp = gdk_display_get_default();
    if (disp != NULL) {
        gtk_style_context_add_provider_for_display(
            disp,
            GTK_STYLE_PROVIDER(provider),
            GTK_STYLE_PROVIDER_PRIORITY_APPLICATION
        );
    }
    g_object_unref(provider);
}

void ui_idle_add(unsigned int cb_id) {
    g_idle_add(on_idle_trampoline, GUINT_TO_POINTER(cb_id));
}

void ui_timeout_add(unsigned int ms, unsigned int cb_id) {
    g_timeout_add(ms, on_timeout_trampoline, GUINT_TO_POINTER(cb_id));
}

void ui_malloc_trim(void) {
    malloc_trim(0);
}

GtkWidget *ui_app_window_new(GtkApplication *app, const char *title, int w, int h) {
    gtk_window_set_default_icon_name("updeck");
    GtkWidget *win = gtk_application_window_new(app);
    gtk_window_set_title(GTK_WINDOW(win), title);
    gtk_window_set_default_size(GTK_WINDOW(win), w, h);
    return win;
}

GtkWidget *ui_modal_window_new(GtkWidget *parent, const char *title, int w, int h) {
    GtkWidget *win = gtk_window_new();
    gtk_window_set_transient_for(GTK_WINDOW(win), GTK_WINDOW(parent));
    gtk_window_set_modal(GTK_WINDOW(win), TRUE);
    gtk_window_set_title(GTK_WINDOW(win), title);
    gtk_window_set_default_size(GTK_WINDOW(win), w, h);
    gtk_window_set_resizable(GTK_WINDOW(win), FALSE);
    return win;
}

GtkWidget *ui_modal_window_new_resizable(GtkWidget *parent, const char *title, int w, int h) {
    GtkWidget *win = gtk_window_new();
    gtk_window_set_transient_for(GTK_WINDOW(win), GTK_WINDOW(parent));
    gtk_window_set_modal(GTK_WINDOW(win), TRUE);
    gtk_window_set_title(GTK_WINDOW(win), title);
    gtk_window_set_default_size(GTK_WINDOW(win), w, h);
    gtk_window_set_resizable(GTK_WINDOW(win), TRUE);
    return win;
}

void ui_window_set_titlebar(GtkWidget *win, GtkWidget *bar) {
    gtk_window_set_titlebar(GTK_WINDOW(win), bar);
}

void ui_window_set_child(GtkWidget *win, GtkWidget *child) {
    gtk_window_set_child(GTK_WINDOW(win), child);
}

void ui_window_present(GtkWidget *win) {
    gtk_window_present(GTK_WINDOW(win));
}

void ui_window_close(GtkWidget *win) {
    gtk_window_close(GTK_WINDOW(win));
}

void ui_window_connect_close_request(GtkWidget *win, unsigned int cb_id) {
    g_signal_connect(win, "close-request", G_CALLBACK(on_close_request), GUINT_TO_POINTER(cb_id));
}

void ui_window_connect_shortcuts(GtkWidget *win, unsigned int cb_id) {
    GtkEventController *ctrl = gtk_event_controller_key_new();
    g_signal_connect(ctrl, "key-pressed", G_CALLBACK(on_key_pressed), GUINT_TO_POINTER(cb_id));
    gtk_widget_add_controller(win, ctrl);
}

GtkWidget *ui_header_bar_new(void) {
    return gtk_header_bar_new();
}

void ui_header_bar_set_title_widget(GtkWidget *hb, GtkWidget *w) {
    gtk_header_bar_set_title_widget(GTK_HEADER_BAR(hb), w);
}

void ui_header_bar_pack_start(GtkWidget *hb, GtkWidget *w) {
    gtk_header_bar_pack_start(GTK_HEADER_BAR(hb), w);
}

void ui_header_bar_pack_end(GtkWidget *hb, GtkWidget *w) {
    gtk_header_bar_pack_end(GTK_HEADER_BAR(hb), w);
}

GtkWidget *ui_box_new(int vertical, int spacing) {
    return gtk_box_new(vertical ? GTK_ORIENTATION_VERTICAL : GTK_ORIENTATION_HORIZONTAL, spacing);
}

void ui_box_append(GtkWidget *box, GtkWidget *child) {
    gtk_box_append(GTK_BOX(box), child);
}

void ui_box_clear(GtkWidget *box) {
    GtkWidget *child = gtk_widget_get_first_child(box);
    while (child != NULL) {
        GtkWidget *next = gtk_widget_get_next_sibling(child);
        gtk_box_remove(GTK_BOX(box), child);
        child = next;
    }
}

GtkWidget *ui_separator_new(int vertical) {
    return gtk_separator_new(vertical ? GTK_ORIENTATION_VERTICAL : GTK_ORIENTATION_HORIZONTAL);
}

GtkWidget *ui_icon_new(const char *icon_name, int pixel_size) {
    GtkWidget *img = gtk_image_new_from_icon_name(icon_name);
    if (pixel_size > 0) {
        gtk_image_set_pixel_size(GTK_IMAGE(img), pixel_size);
    }
    return img;
}

GtkWidget *ui_label_new(const char *text) {
    return gtk_label_new(text);
}

void ui_label_set_text(GtkWidget *lbl, const char *text) {
    gtk_label_set_text(GTK_LABEL(lbl), text);
}

void ui_label_set_ellipsize_end(GtkWidget *lbl) {
    gtk_label_set_ellipsize(GTK_LABEL(lbl), PANGO_ELLIPSIZE_END);
}

void ui_label_set_xalign(GtkWidget *lbl, float xalign) {
    gtk_label_set_xalign(GTK_LABEL(lbl), xalign);
}

void ui_label_set_wrap(GtkWidget *lbl) {
    gtk_label_set_wrap(GTK_LABEL(lbl), TRUE);
    gtk_label_set_wrap_mode(GTK_LABEL(lbl), PANGO_WRAP_WORD_CHAR);
}

GtkWidget *ui_button_new(const char *label) {
    return gtk_button_new_with_label(label);
}

GtkWidget *ui_button_new_empty(void) {
    return gtk_button_new();
}

void ui_button_set_child(GtkWidget *btn, GtkWidget *child) {
    gtk_button_set_child(GTK_BUTTON(btn), child);
}

void ui_button_set_label(GtkWidget *btn, const char *label) {
    gtk_button_set_label(GTK_BUTTON(btn), label);
}

GtkWidget *ui_button_new_icon_label(const char *icon_name, const char *label) {
    GtkWidget *btn = gtk_button_new();
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
    gtk_widget_set_halign(box, GTK_ALIGN_CENTER);
    GtkWidget *img = gtk_image_new_from_icon_name(icon_name);
    gtk_image_set_pixel_size(GTK_IMAGE(img), 15);
    GtkWidget *lbl = gtk_label_new(label);
    gtk_box_append(GTK_BOX(box), img);
    gtk_box_append(GTK_BOX(box), lbl);
    gtk_button_set_child(GTK_BUTTON(btn), box);
    return btn;
}

GtkWidget *ui_check_button_new(void) {
    return gtk_check_button_new();
}

int ui_check_button_get_active(GtkWidget *cb) {
    return gtk_check_button_get_active(GTK_CHECK_BUTTON(cb)) ? 1 : 0;
}

void ui_check_button_set_active(GtkWidget *cb, int active) {
    gtk_check_button_set_active(GTK_CHECK_BUTTON(cb), active ? TRUE : FALSE);
}

GtkWidget *ui_search_entry_new(const char *placeholder) {
    GtkWidget *w = gtk_search_entry_new();
    if (placeholder != NULL) {
        g_object_set(G_OBJECT(w), "placeholder-text", placeholder, NULL);
    }
    return w;
}

GtkWidget *ui_entry_new(const char *placeholder) {
    GtkWidget *w = gtk_entry_new();
    if (placeholder != NULL) {
        gtk_entry_set_placeholder_text(GTK_ENTRY(w), placeholder);
    }
    return w;
}

GtkWidget *ui_password_entry_new(void) {
    GtkWidget *w = gtk_password_entry_new();
    gtk_password_entry_set_show_peek_icon(GTK_PASSWORD_ENTRY(w), TRUE);
    return w;
}

const char *ui_editable_get_text(GtkWidget *w) {
    return gtk_editable_get_text(GTK_EDITABLE(w));
}

void ui_editable_set_text(GtkWidget *w, const char *text) {
    gtk_editable_set_text(GTK_EDITABLE(w), text ? text : "");
}

GtkWidget *ui_scrolled_window_new(int vexpand, int min_h) {
    GtkWidget *sw = gtk_scrolled_window_new();
    gtk_widget_set_hexpand(sw, TRUE);
    gtk_widget_set_vexpand(sw, vexpand ? TRUE : FALSE);
    if (min_h > 0) {
        gtk_scrolled_window_set_min_content_height(GTK_SCROLLED_WINDOW(sw), min_h);
    }
    return sw;
}

void ui_scrolled_window_set_child(GtkWidget *sw, GtkWidget *child) {
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(sw), child);
}

void ui_scrolled_window_set_no_hscroll(GtkWidget *sw) {
    gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(sw), GTK_POLICY_NEVER, GTK_POLICY_AUTOMATIC);
}

GtkWidget *ui_progress_bar_new(void) {
    GtkWidget *pb = gtk_progress_bar_new();
    gtk_progress_bar_set_pulse_step(GTK_PROGRESS_BAR(pb), 0.14);
    return pb;
}

void ui_progress_bar_pulse(GtkWidget *pb) {
    gtk_progress_bar_pulse(GTK_PROGRESS_BAR(pb));
}

void ui_progress_bar_set_fraction(GtkWidget *pb, double frac) {
    gtk_progress_bar_set_fraction(GTK_PROGRESS_BAR(pb), frac);
}

GtkWidget *ui_text_view_new_log(void) {
    GtkWidget *tv = gtk_text_view_new();
    gtk_text_view_set_editable(GTK_TEXT_VIEW(tv), FALSE);
    gtk_text_view_set_monospace(GTK_TEXT_VIEW(tv), TRUE);
    gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(tv), GTK_WRAP_WORD_CHAR);
    return tv;
}

GtkWidget *ui_text_view_new_editor(const char *initial_text) {
    GtkWidget *tv = gtk_text_view_new();
    gtk_text_view_set_editable(GTK_TEXT_VIEW(tv), TRUE);
    gtk_text_view_set_monospace(GTK_TEXT_VIEW(tv), TRUE);
    gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(tv), GTK_WRAP_NONE);
    gtk_text_view_set_left_margin(GTK_TEXT_VIEW(tv), 10);
    gtk_text_view_set_right_margin(GTK_TEXT_VIEW(tv), 10);
    gtk_text_view_set_top_margin(GTK_TEXT_VIEW(tv), 8);
    gtk_text_view_set_bottom_margin(GTK_TEXT_VIEW(tv), 8);
    if (initial_text != NULL) {
        GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
        gtk_text_buffer_set_text(buf, initial_text, -1);
    }
    return tv;
}

void ui_text_view_set_text(GtkWidget *tv, const char *text) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    gtk_text_buffer_set_text(buf, text ? text : "", -1);
}

char *ui_text_view_get_text(GtkWidget *tv) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    GtkTextIter start, end;
    gtk_text_buffer_get_bounds(buf, &start, &end);
    return gtk_text_buffer_get_text(buf, &start, &end, FALSE);
}

void ui_free_str(char *s) {
    if (s != NULL) {
        g_free(s);
    }
}

void ui_text_view_clear(GtkWidget *tv) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    gtk_text_buffer_set_text(buf, "", 0);
}

void ui_text_view_append_line(GtkWidget *tv, const char *line) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    // Cap log buffer at 1200 lines so long sessions never grow unbounded.
    int lines = gtk_text_buffer_get_line_count(buf);
    if (lines > 1200) {
        GtkTextIter start, cut;
        gtk_text_buffer_get_start_iter(buf, &start);
        gtk_text_buffer_get_iter_at_line(buf, &cut, lines - 1000);
        gtk_text_buffer_delete(buf, &start, &cut);
    }
    GtkTextIter end;
    gtk_text_buffer_get_end_iter(buf, &end);
    gtk_text_buffer_insert(buf, &end, line, -1);
    gtk_text_buffer_insert(buf, &end, "\n", 1);
    gtk_text_view_scroll_to_mark(GTK_TEXT_VIEW(tv), gtk_text_buffer_get_insert(buf), 0.0, FALSE, 0.0, 1.0);
}

void ui_text_view_copy_all(GtkWidget *tv) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    GtkTextIter start, end;
    gtk_text_buffer_get_bounds(buf, &start, &end);
    char *txt = gtk_text_buffer_get_text(buf, &start, &end, FALSE);
    if (txt != NULL) {
        GdkDisplay *disp = gdk_display_get_default();
        if (disp != NULL) {
            gdk_clipboard_set_text(gdk_display_get_clipboard(disp), txt);
        }
        g_free(txt);
    }
}

GtkWidget *ui_spinner_new(void) {
    return gtk_spinner_new();
}

void ui_spinner_set_running(GtkWidget *sp, int running) {
    gtk_widget_set_visible(sp, running ? TRUE : FALSE);
    if (running) {
        gtk_spinner_start(GTK_SPINNER(sp));
    } else {
        gtk_spinner_stop(GTK_SPINNER(sp));
    }
}

void ui_widget_add_css_class(GtkWidget *w, const char *cls) {
    gtk_widget_add_css_class(w, cls);
}

void ui_widget_remove_css_class(GtkWidget *w, const char *cls) {
    gtk_widget_remove_css_class(w, cls);
}

void ui_widget_set_sensitive(GtkWidget *w, int sensitive) {
    gtk_widget_set_sensitive(w, sensitive ? TRUE : FALSE);
}

void ui_widget_set_visible(GtkWidget *w, int visible) {
    gtk_widget_set_visible(w, visible ? TRUE : FALSE);
}

void ui_widget_set_hexpand(GtkWidget *w, int hexpand) {
    gtk_widget_set_hexpand(w, hexpand ? TRUE : FALSE);
}

void ui_widget_set_vexpand(GtkWidget *w, int vexpand) {
    gtk_widget_set_vexpand(w, vexpand ? TRUE : FALSE);
}

void ui_widget_set_halign(GtkWidget *w, int align) {
    gtk_widget_set_halign(w, (GtkAlign)align);
}

void ui_widget_set_valign(GtkWidget *w, int align) {
    gtk_widget_set_valign(w, (GtkAlign)align);
}

void ui_widget_set_size_request(GtkWidget *w, int width, int height) {
    gtk_widget_set_size_request(w, width, height);
}

void ui_widget_set_margins(GtkWidget *w, int start, int end, int top, int bottom) {
    gtk_widget_set_margin_start(w, start);
    gtk_widget_set_margin_end(w, end);
    gtk_widget_set_margin_top(w, top);
    gtk_widget_set_margin_bottom(w, bottom);
}

void ui_widget_set_tooltip(GtkWidget *w, const char *tip) {
    gtk_widget_set_tooltip_text(w, tip);
}

void ui_widget_grab_focus(GtkWidget *w) {
    gtk_widget_grab_focus(w);
}

void ui_connect_signal(GtkWidget *w, const char *sig, unsigned int cb_id) {
    g_signal_connect(w, sig, G_CALLBACK(on_void_signal), GUINT_TO_POINTER(cb_id));
}
