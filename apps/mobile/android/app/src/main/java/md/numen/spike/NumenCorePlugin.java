package md.numen.spike;

import android.content.Context;
import android.content.pm.ApplicationInfo;
import android.util.Log;

import java.io.File;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

/** NumenCorePlugin starts the Go core and says where the page may reach it. */
@CapacitorPlugin(name = "NumenCore")
public class NumenCorePlugin extends Plugin {

    private static final String TAG = "NumenCore";

    private static final CoreHolder<bind.Core> CORE_HOLDER = new CoreHolder<>(bind.Bind::newCore);

    private static final ExecutorService LIFECYCLE_EXECUTOR = Executors.newSingleThreadExecutor();

    @Override
    public void load() {
        getCore();
    }

    private bind.Core getCore() {
        return CORE_HOLDER.get(created -> {
            Context appContext = getContext().getApplicationContext();
            created.setKeyVault(new AndroidKeyVault(appContext != null ? appContext : getContext()));
            if ((getContext().getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
                created.setSettingsFile(new File(getContext().getFilesDir(), "numen.json").getAbsolutePath());
            }
        });
    }

    @PluginMethod
    public void start(PluginCall call) {
        bind.Core core = getCore();
        String dir = getContext().getFilesDir().getAbsolutePath();
        // Opening a vault reads every file in it, so it happens off the thread
        // that draws.
        new Thread(() -> {
            try {
                long port = core.start(dir);
                JSObject said = new JSObject();
                said.put("port", port);
                said.put("token", core.token());
                said.put("dir", dir);
                call.resolve(said);
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        }).start();
    }

    @PluginMethod
    public void stop(PluginCall call) {
        bind.Core core = getCore();
        new Thread(() -> {
            try {
                core.stop();
                call.resolve();
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        }).start();
    }

    /** Tells the plugins of the core that the application left the screen. */
    @PluginMethod
    public void suspend(PluginCall call) {
        follow(false, call);
    }

    /** Tells the plugins of the core that the application is on the screen again. */
    @PluginMethod
    public void resume(PluginCall call) {
        follow(true, call);
    }

    /** Called by the activity as it comes to the screen and leaves it. */
    void follow(boolean isOnScreen) {
        follow(isOnScreen, null);
    }

    // Suspend waits for the last pass of the sync, so neither call runs on the thread that draws.
    private void follow(boolean isOnScreen, PluginCall call) {
        bind.Core core = getCore();
        LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                if (isOnScreen) {
                    core.resume();
                } else {
                    core.suspend();
                }
                if (call != null) {
                    call.resolve();
                }
            } catch (Exception why) {
                Log.w(TAG, "the plugins did not follow the screen", why);
                if (call != null) {
                    call.reject(why.getMessage(), why);
                }
            }
        });
    }
}
