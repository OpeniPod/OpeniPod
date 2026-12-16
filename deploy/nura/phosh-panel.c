/* GTK 3 module for the dedicated OpeniPod Phosh session.
 * Loaded only by the user's mobi.phosh.Shell.service. Phosh keeps its lock
 * screen, power menu, volume overlay and top panel. */
#include <gio/gio.h>
#include <gmodule.h>

extern GObject *phosh_shell_get_default(void) __attribute__((weak));

static void
filter_action(GActionGroup *group, const char *name, gpointer data)
{
    (void)data;
    if (!g_str_equal(name, "launch-panel") &&
        !g_str_equal(name, "launch-mobile-panel") &&
        !g_str_equal(name, "logout"))
        return;

    GAction *action = g_action_map_lookup_action(G_ACTION_MAP(group), name);
    if (G_IS_SIMPLE_ACTION(action))
        g_simple_action_set_enabled(G_SIMPLE_ACTION(action), FALSE);
}

static gboolean
configure_panel(gpointer data)
{
    (void)data;
    GObject *shell = phosh_shell_get_default();
    if (shell == NULL) {
        g_warning("OpeniPod: Phosh shell is unavailable");
        return G_SOURCE_REMOVE;
    }

    GParamSpec *overview = g_object_class_find_property(
        G_OBJECT_GET_CLASS(shell), "overview-visible");
    if (overview == NULL || !(overview->flags & G_PARAM_WRITABLE) ||
        (overview->flags & G_PARAM_CONSTRUCT_ONLY)) {
        g_warning("OpeniPod: incompatible Phosh overview property");
        return G_SOURCE_REMOVE;
    }
    g_object_set(shell, "overview-visible", FALSE, NULL);

    if (G_IS_ACTION_GROUP(shell) && G_IS_ACTION_MAP(shell)) {
        GActionGroup *group = G_ACTION_GROUP(shell);
        g_signal_connect(group, "action-added", G_CALLBACK(filter_action), NULL);
        g_auto(GStrv) names = g_action_group_list_actions(group);
        for (char **name = names; *name; name++)
            filter_action(group, *name, NULL);
    }

    g_message("OpeniPod: dedicated Phosh panel enabled");
    return G_SOURCE_REMOVE;
}

G_MODULE_EXPORT void
gtk_module_init(int *argc, char ***argv)
{
    (void)argc;
    (void)argv;
    if (phosh_shell_get_default != NULL)
        g_idle_add_full(G_PRIORITY_HIGH, configure_panel, NULL, NULL);
}
