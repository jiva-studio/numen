package md.numen.notes;

import android.os.Bundle;

import androidx.activity.OnBackPressedCallback;

import com.getcapacitor.BridgeActivity;
import com.getcapacitor.PluginHandle;

public class MainActivity extends BridgeActivity {
    @Override
    public void onCreate(Bundle state) {
        registerPlugin(NumenCorePlugin.class);
        registerPlugin(PlayBillingPlugin.class);
        super.onCreate(state);
        hideOnBack();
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

    private void hideOnBack() {
        // The page saves the edits of a note once it is hidden, and a finished activity stops the page during the write.
        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override
            public void handleOnBackPressed() {
                moveTaskToBack(true);
            }
        });
    }

    private void followScreen(boolean isOnScreen) {
        if (getBridge() == null) {
            return;
        }
        PluginHandle handle = getBridge().getPlugin("NumenCore");
        if (handle != null && handle.getInstance() instanceof NumenCorePlugin) {
            ((NumenCorePlugin) handle.getInstance()).follow(isOnScreen);
        }
    }
}
