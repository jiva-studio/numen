package md.numen.notes;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import androidx.appcompat.app.AppCompatDelegate;
import com.getcapacitor.JSObject;
import java.util.ArrayList;
import java.util.List;
import org.junit.Test;

public class NumenCorePluginTest {

    /** A plugin whose page listens to the events of the names given. */
    private static final class PluginOfPage extends NumenCorePlugin {
        final List<String> sent = new ArrayList<>();
        private final List<String> listened;

        PluginOfPage(String... listened) {
            this.listened = List.of(listened);
        }

        @Override
        protected boolean hasListeners(String eventName) {
            return listened.contains(eventName);
        }

        @Override
        protected void notifyListeners(String eventName, JSObject data) {
            sent.add(eventName);
        }
    }

    @Test
    public void theBarsFollowTheDarkModeOfTheSettings() {
        assertEquals(AppCompatDelegate.MODE_NIGHT_YES, NumenCorePlugin.getNightMode("dark"));
        assertEquals(AppCompatDelegate.MODE_NIGHT_NO, NumenCorePlugin.getNightMode("light"));
        assertEquals(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM, NumenCorePlugin.getNightMode("system"));
    }

    @Test
    public void backGoesToThePageThatListensToIt() {
        PluginOfPage plugin = new PluginOfPage("back");

        assertTrue(plugin.sendBack());
        assertEquals(List.of("back"), plugin.sent);
    }

    @Test
    public void backIsLeftToTheActivityWhileNoPageListens() {
        PluginOfPage plugin = new PluginOfPage("microphoneLevel");

        assertFalse(plugin.sendBack());
        assertEquals(List.of(), plugin.sent);
    }
}
