package md.numen.notes;

import android.content.res.Configuration;
import android.os.Bundle;

import androidx.activity.OnBackPressedCallback;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsControllerCompat;

import com.getcapacitor.BridgeActivity;
import com.getcapacitor.PluginHandle;

public class MainActivity extends BridgeActivity {
    @Override
    public void onCreate(Bundle state) {
        registerPlugin(NumenCorePlugin.class);
        registerPlugin(PlayBillingPlugin.class);
        super.onCreate(state);
        followBack();
    }

    @Override
    public void onStart() {
        super.onStart();
        followScreen(true);
    }

    @Override
    public void onStop() {
        // A rotation recreates the activity, and that is not leaving the screen.
        if (!isChangingConfigurations()) {
            followScreen(false);
        }
        super.onStop();
    }

    @Override
    public void onConfigurationChanged(Configuration config) {
        super.onConfigurationChanged(config);
        // SystemBars of Capacitor keeps the icons of the mode the app started in.
        boolean isNight = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)
                == Configuration.UI_MODE_NIGHT_YES;
        WindowInsetsControllerCompat bars = WindowCompat.getInsetsController(getWindow(), getWindow().getDecorView());
        bars.setAppearanceLightStatusBars(!isNight);
        bars.setAppearanceLightNavigationBars(!isNight);
    }

    private void followBack() {
        // The page decides what back leads to. With no page to ask, the task is hidden and not finished: a finished
        // activity stops the page during a write.
        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override
            public void handleOnBackPressed() {
                NumenCorePlugin plugin = getCorePlugin();
                if (plugin == null || !plugin.sendBack()) {
                    moveTaskToBack(true);
                }
            }
        });
    }

    private void followScreen(boolean isOnScreen) {
        NumenCorePlugin plugin = getCorePlugin();
        if (plugin != null) {
            plugin.follow(isOnScreen);
        }
    }

    private NumenCorePlugin getCorePlugin() {
        PluginHandle handle = getBridge() == null ? null : getBridge().getPlugin("NumenCore");
        return handle != null && handle.getInstance() instanceof NumenCorePlugin
                ? (NumenCorePlugin) handle.getInstance()
                : null;
    }
}
