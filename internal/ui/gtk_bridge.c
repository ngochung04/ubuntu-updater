#include "gtk_bridge.h"

extern void goSignalCallback(unsigned int id);
extern gboolean goCloseRequestCallback(unsigned int id);
extern gboolean goIdleCallback(unsigned int id);

static void on_void_signal(gpointer instance, gpointer data) {
    (void)instance;
    goSignalCallback(GPOINTER_TO_UINT(data));
}

static void on_notify_signal(GObject *obj, GParamSpec *pspec, gpointer data) {
    (void)obj;
    (void)pspec;
    goSignalCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_close_request(GtkWindow *win, gpointer data) {
    (void)win;
    return goCloseRequestCallback(GPOINTER_TO_UINT(data));
}

static gboolean on_idle_trampoline(gpointer data) {
    return goIdleCallback(GPOINTER_TO_UINT(data));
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

GtkWidget *ui_app_window_new(GtkApplication *app, const char *title, int w, int h) {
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

GtkWidget *ui_label_new(const char *text) {
    return gtk_label_new(text);
}

void ui_label_set_text(GtkWidget *lbl, const char *text) {
    gtk_label_set_text(GTK_LABEL(lbl), text);
}

void ui_label_set_ellipsize_end(GtkWidget *lbl) {
    gtk_label_set_ellipsize(GTK_LABEL(lbl), PANGO_ELLIPSIZE_END);
}

GtkWidget *ui_button_new(const char *label) {
    return gtk_button_new_with_label(label);
}

void ui_button_set_label(GtkWidget *btn, const char *label) {
    gtk_button_set_label(GTK_BUTTON(btn), label);
}

GtkWidget *ui_toggle_button_new(const char *label) {
    return gtk_toggle_button_new_with_label(label);
}

int ui_toggle_button_get_active(GtkWidget *btn) {
    return gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(btn)) ? 1 : 0;
}

void ui_toggle_button_set_active(GtkWidget *btn, int active) {
    gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(btn), active ? TRUE : FALSE);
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

GtkWidget *ui_password_entry_new(void) {
    GtkWidget *w = gtk_password_entry_new();
    gtk_password_entry_set_show_peek_icon(GTK_PASSWORD_ENTRY(w), TRUE);
    return w;
}

const char *ui_editable_get_text(GtkWidget *w) {
    return gtk_editable_get_text(GTK_EDITABLE(w));
}

GtkStringList *ui_string_list_new(void) {
    return gtk_string_list_new(NULL);
}

void ui_string_list_append(GtkStringList *list, const char *s) {
    gtk_string_list_append(list, s);
}

GtkWidget *ui_drop_down_new(GtkStringList *list) {
    GtkWidget *dd = gtk_drop_down_new(G_LIST_MODEL(list), NULL);
    return dd;
}

void ui_drop_down_set_string_list(GtkWidget *dd, GtkStringList *list) {
    gtk_drop_down_set_model(GTK_DROP_DOWN(dd), G_LIST_MODEL(list));
    g_object_unref(list);
}

unsigned int ui_drop_down_get_selected(GtkWidget *dd) {
    return gtk_drop_down_get_selected(GTK_DROP_DOWN(dd));
}

void ui_drop_down_set_selected(GtkWidget *dd, unsigned int idx) {
    gtk_drop_down_set_selected(GTK_DROP_DOWN(dd), idx);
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

GtkWidget *ui_expander_new(const char *label) {
    return gtk_expander_new(label);
}

void ui_expander_set_expanded(GtkWidget *exp, int expanded) {
    gtk_expander_set_expanded(GTK_EXPANDER(exp), expanded ? TRUE : FALSE);
}

void ui_expander_set_child(GtkWidget *exp, GtkWidget *child) {
    gtk_expander_set_child(GTK_EXPANDER(exp), child);
}

GtkWidget *ui_text_view_new_log(void) {
    GtkWidget *tv = gtk_text_view_new();
    gtk_text_view_set_editable(GTK_TEXT_VIEW(tv), FALSE);
    gtk_text_view_set_monospace(GTK_TEXT_VIEW(tv), TRUE);
    gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(tv), GTK_WRAP_WORD_CHAR);
    return tv;
}

void ui_text_view_clear(GtkWidget *tv) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    gtk_text_buffer_set_text(buf, "", 0);
}

void ui_text_view_append_line(GtkWidget *tv, const char *line) {
    GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(tv));
    GtkTextIter end;
    gtk_text_buffer_get_end_iter(buf, &end);
    gtk_text_buffer_insert(buf, &end, line, -1);
    gtk_text_buffer_insert(buf, &end, "\n", 1);
    gtk_text_view_scroll_to_mark(GTK_TEXT_VIEW(tv), gtk_text_buffer_get_insert(buf), 0.0, FALSE, 0.0, 1.0);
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

void ui_widget_set_margins(GtkWidget *w, int start, int end, int top, int bottom) {
    gtk_widget_set_margin_start(w, start);
    gtk_widget_set_margin_end(w, end);
    gtk_widget_set_margin_top(w, top);
    gtk_widget_set_margin_bottom(w, bottom);
}

void ui_widget_set_tooltip(GtkWidget *w, const char *tip) {
    gtk_widget_set_tooltip_text(w, tip);
}

void ui_connect_signal(GtkWidget *w, const char *sig, unsigned int cb_id) {
    g_signal_connect(w, sig, G_CALLBACK(on_void_signal), GUINT_TO_POINTER(cb_id));
}

void ui_connect_notify_selected(GtkWidget *dd, unsigned int cb_id) {
    g_signal_connect(dd, "notify::selected", G_CALLBACK(on_notify_signal), GUINT_TO_POINTER(cb_id));
}
