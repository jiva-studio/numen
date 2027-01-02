package md.numen.notes;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.util.Log;
import android.webkit.MimeTypeMap;

import androidx.activity.result.ActivityResult;
import androidx.appcompat.app.AppCompatDelegate;
import androidx.core.content.FileProvider;
import androidx.work.ExistingWorkPolicy;
import androidx.work.OneTimeWorkRequest;
import androidx.work.OutOfQuotaPolicy;
import androidx.work.WorkManager;

import java.io.File;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import com.getcapacitor.JSObject;
import com.getcapacitor.PermissionState;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.ActivityCallback;
import com.getcapacitor.annotation.CapacitorPlugin;
import com.getcapacitor.annotation.Permission;
import com.getcapacitor.annotation.PermissionCallback;

/**
 * NumenCorePlugin starts the Go core and says where the page may reach it. It asks for the screen lock before the page
 * shows the recovery words the core keeps, hands text to the share sheet and the clipboard, opens a file of a vault in
 * another app, passes the back of Android to the page, and draws the bars of Android in
 * the dark mode of the settings.
 */
@CapacitorPlugin(name = "NumenCore", permissions = {
        @Permission(alias = "microphone", strings = {Manifest.permission.RECORD_AUDIO})
})
public class NumenCorePlugin extends Plugin {

    private static final String TAG = "NumenCore";
    private static final String MICROPHONE = "microphone";
    private static final String MICROPHONE_DENIED = "microphone-denied";
    private static final String NO_APP = "no-app";
    private static final String BACK = "back";
    private static final String SCREEN_LOCK_CANCELED = "screen-lock-canceled";
    private static final String SUSPEND_WORK = "md.numen.notes.suspend";

    private static final CoreHolder<core.Core_> CORE_HOLDER = new CoreHolder<>(core.Core::newCore);

    static final ExecutorService LIFECYCLE_EXECUTOR = Executors.newSingleThreadExecutor();

    // The answer of the screen lock is passed on off the thread that draws.
    private static final ExecutorService SCREEN_LOCK_EXECUTOR = Executors.newSingleThreadExecutor();

    // The step that waits for the screen lock asked on a version before API 30.
    private Runnable afterScreenLock;

    private final AndroidMicrophone microphone = new AndroidMicrophone();
    private volatile boolean isOnScreen;

    @Override
    public void load() {
        getCore();
        isOnScreen = true;
    }

    private core.Core_ getCore() {
        return CORE_HOLDER.get(created -> {
            Context appContext = getContext().getApplicationContext();
            Context context = appContext != null ? appContext : getContext();
            created.setKeyVault(new AndroidKeyVault(context));
            created.setDeviceName(getDeviceName());
            created.setBuild(getBuild(context));
        });
    }

    @PluginMethod
    public void start(PluginCall call) {
        core.Core_ core = getCore();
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
                said.put("syncService", core.getServiceName("sync"));
                said.put("accountService", core.getServiceName("account"));
                said.put("computeService", core.getServiceName("compute"));
                said.put("chatHistoryService", core.getServiceName("chatHistory"));
                said.put("termsUrl", core.getLegalURL("terms"));
                said.put("privacyUrl", core.getLegalURL("privacy"));
                said.put("computePrivacyUrl", core.getLegalURL("computePrivacy"));
                said.put("subscriptionsUrl", core.getSubscriptionsURL());
                said.put("appVersion", getAppVersion(getContext()));
                call.resolve(said);
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        }).start();
    }

    @PluginMethod
    public void stop(PluginCall call) {
        core.Core_ core = getCore();
        LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                cancelMicrophone();
                core.stop();
                call.resolve();
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        });
    }

    /** Requests microphone access and starts its audio stream in the core. */
    @PluginMethod
    public void openAudio(PluginCall call) {
        if (getPermissionState(MICROPHONE) == PermissionState.GRANTED) {
            startMicrophone(call);
        } else {
            requestPermissionForAlias(MICROPHONE, call, "onMicrophonePermission");
        }
    }

    @PermissionCallback
    private void onMicrophonePermission(PluginCall call) {
        if (getPermissionState(MICROPHONE) == PermissionState.GRANTED) {
            startMicrophone(call);
        } else {
            call.reject("Microphone access was denied.", MICROPHONE_DENIED);
        }
    }

    /** Stops this audio source, or discards it when its recognition was cancelled. */
    @PluginMethod
    public void closeAudio(PluginCall call) {
        String sourceId = call.getString("sourceId");
        if (sourceId == null || sourceId.isEmpty()) {
            call.reject("The audio source is missing.");
            return;
        }
        boolean shouldDiscard = Boolean.TRUE.equals(call.getBoolean("shouldDiscard", false));
        LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                microphone.stop(sourceId, shouldDiscard);
                if (shouldDiscard) {
                    getCore().getAudio().discard(sourceId);
                }
                call.resolve();
            } catch (Exception why) {
                call.reject("The microphone could not be stopped.", why);
            }
        });
    }

    private void startMicrophone(PluginCall call) {
        LIFECYCLE_EXECUTOR.execute(() -> {
            if (!isOnScreen) {
                call.reject("The app is not on screen.");
                return;
            }
            try {
                String sourceId = microphone.open(
                        getContext(), getCore().getAudio(), this::reportMicrophoneLevel, this::reportMicrophoneError);
                JSObject answer = new JSObject();
                answer.put("sourceId", sourceId);
                call.resolve(answer);
            } catch (SecurityException why) {
                call.reject("Microphone access was denied.", MICROPHONE_DENIED, why);
            } catch (Exception why) {
                call.reject("The microphone could not be started.", why);
            }
        });
    }

    private void reportMicrophoneLevel(String sourceId, double level) {
        JSObject event = new JSObject();
        event.put("sourceId", sourceId);
        event.put("level", level);
        getActivity().runOnUiThread(() -> notifyListeners("microphoneLevel", event));
    }

    private void reportMicrophoneError(String sourceId, Exception why) {
        Log.w(TAG, "The microphone stream failed.", why);
        JSObject event = new JSObject();
        event.put("sourceId", sourceId);
        getActivity().runOnUiThread(() -> notifyListeners("microphoneError", event));
    }

    @Override
    protected void handleOnDestroy() {
        isOnScreen = false;
        LIFECYCLE_EXECUTOR.execute(this::cancelMicrophone);
        super.handleOnDestroy();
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
        this.isOnScreen = isOnScreen;
        core.Core_ core = getCore();
        LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                if (isOnScreen) {
                    core.resume();
                } else {
                    cancelMicrophone();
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
        if (!isOnScreen && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            enqueueSuspendWork();
        }
    }

    // A running job keeps the process out of the cached state, where the freezer would stop the suspend mid-way.
    private void enqueueSuspendWork() {
        OneTimeWorkRequest request = new OneTimeWorkRequest.Builder(SuspendWorker.class)
                .setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)
                .build();
        WorkManager.getInstance(getContext()).enqueueUniqueWork(SUSPEND_WORK, ExistingWorkPolicy.REPLACE, request);
    }

    private void cancelMicrophone() {
        try {
            microphone.stop(null, true);
        } catch (InterruptedException why) {
            Thread.currentThread().interrupt();
            Log.w(TAG, "The microphone did not finish stopping.", why);
        } catch (RuntimeException why) {
            Log.w(TAG, "The microphone did not stop.", why);
        }
    }

    /** Sends the back of Android to the page, and returns false when no page listens to it. */
    boolean sendBack() {
        if (!hasListeners(BACK)) {
            return false;
        }
        notifyListeners(BACK, new JSObject());
        return true;
    }

    /** Puts the app behind the one the person used before. The activity stays, so the page can finish its writes. */
    @PluginMethod
    public void moveToBackground(PluginCall call) {
        getActivity().runOnUiThread(() -> {
            getActivity().moveTaskToBack(true);
            call.resolve();
        });
    }

    /** Applies the dark mode of the settings to the bars of Android: "dark", "light", or "system" as the phone is set. */
    @PluginMethod
    public void setDarkMode(PluginCall call) {
        int nightMode = getNightMode(call.getString("mode", "system"));
        getActivity().runOnUiThread(() -> {
            AppCompatDelegate.setDefaultNightMode(nightMode);
            call.resolve();
        });
    }

    static int getNightMode(String mode) {
        switch (mode) {
            case "dark":
                return AppCompatDelegate.MODE_NIGHT_YES;
            case "light":
                return AppCompatDelegate.MODE_NIGHT_NO;
            default:
                return AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM;
        }
    }

    /**
     * Resolves once the screen lock passed, at once on a phone with no screen lock, and rejects when it did not pass, with
     * "screen-lock-canceled" when the person canceled it. The system shows the title and the description of the call.
     */
    @PluginMethod
    public void checkScreenLock(PluginCall call) {
        askScreenLock(call, call::resolve);
    }

    /** Opens the share sheet with the text. */
    @PluginMethod
    public void shareText(PluginCall call) {
        Intent send = new Intent(Intent.ACTION_SEND)
                .setType("text/plain")
                .putExtra(Intent.EXTRA_TEXT, call.getString("text", ""));
        getActivity().runOnUiThread(() -> {
            getActivity().startActivity(Intent.createChooser(send, null));
            call.resolve();
        });
    }

    /**
     * Shows the file at the absolute path in the app of the phone for its kind. Rejects with "no-app" when no app takes
     * it, and with the reason when the file is outside the vaults the file provider serves.
     */
    @PluginMethod
    public void openFile(PluginCall call) {
        String path = call.getString("path", "");
        File file = new File(path);
        Uri uri;
        try {
            uri = FileProvider.getUriForFile(getContext(), getContext().getPackageName() + ".fileprovider", file);
        } catch (IllegalArgumentException why) {
            call.reject(why.getMessage(), why);
            return;
        }
        String name = file.getName();
        String extension = name.substring(name.lastIndexOf('.') + 1).toLowerCase(Locale.ROOT);
        String type = MimeTypeMap.getSingleton().getMimeTypeFromExtension(extension);
        Intent view = new Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, type != null ? type : "*/*")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        getActivity().runOnUiThread(() -> {
            try {
                getActivity().startActivity(view);
                call.resolve();
            } catch (ActivityNotFoundException why) {
                call.reject(why.getMessage(), NO_APP);
            }
        });
    }

    /** Copies the text to the clipboard. */
    @PluginMethod
    public void copyText(PluginCall call) {
        String text = call.getString("text", "");
        getActivity().runOnUiThread(() -> {
            ClipboardManager clipboard = (ClipboardManager) getContext().getSystemService(Context.CLIPBOARD_SERVICE);
            if (clipboard == null) {
                call.reject("the phone has no clipboard");
                return;
            }
            try {
                clipboard.setPrimaryClip(ClipData.newPlainText("", text));
                call.resolve();
            } catch (RuntimeException why) {
                call.reject(why.getMessage(), why);
            }
        });
    }

    /** Copies the text marked sensitive under the label of the call and clears the clipboard a minute later. */
    @PluginMethod
    public void copySensitiveText(PluginCall call) {
        String text = call.getString("text", "");
        String label = call.getString("label", "");
        getActivity().runOnUiThread(() -> {
            try {
                SensitiveClipboard.copy(getContext(), label, text);
                call.resolve();
            } catch (RuntimeException why) {
                call.reject(why.getMessage(), why);
            }
        });
    }

    @ActivityCallback
    private void onScreenLockResult(PluginCall call, ActivityResult result) {
        Runnable passed = afterScreenLock;
        afterScreenLock = null;
        ScreenLock.Outcome outcome = ScreenLock.getConfirmOutcome(result.getResultCode());
        if (outcome == ScreenLock.Outcome.CANCELED) {
            rejectCanceledScreenLock(call);
            return;
        }
        if (outcome != ScreenLock.Outcome.PASSED || passed == null) {
            call.reject("the screen lock did not pass");
            return;
        }
        SCREEN_LOCK_EXECUTOR.execute(passed);
    }

    private static void rejectCanceledScreenLock(PluginCall call) {
        call.reject("the screen lock was canceled", SCREEN_LOCK_CANCELED);
    }

    private void askScreenLock(PluginCall call, Runnable passed) {
        if (!ScreenLock.isSet(getContext())) {
            SCREEN_LOCK_EXECUTOR.execute(passed);
            return;
        }
        String title = call.getString("title", "");
        String description = call.getString("description", "");
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            ScreenLock.Answer answer = new ScreenLock.Answer() {
                @Override
                public void pass() {
                    passed.run();
                }

                @Override
                public void cancel() {
                    rejectCanceledScreenLock(call);
                }

                @Override
                public void fail(String reason) {
                    call.reject(reason);
                }
            };
            getActivity().runOnUiThread(
                    () -> ScreenLock.ask(getActivity(), title, description, SCREEN_LOCK_EXECUTOR, answer));
            return;
        }
        Intent confirm = ScreenLock.createConfirmIntent(getContext(), title, description);
        if (confirm == null) {
            SCREEN_LOCK_EXECUTOR.execute(passed);
            return;
        }
        afterScreenLock = passed;
        getActivity().runOnUiThread(() -> startActivityForResult(call, confirm, "onScreenLockResult"));
    }

    // The time of the last install or update of the package, which changes with every build put on the phone, also one
    // that keeps its version code.
    static String getBuild(Context context) {
        try {
            return String.valueOf(context.getPackageManager().getPackageInfo(context.getPackageName(), 0).lastUpdateTime);
        } catch (PackageManager.NameNotFoundException why) {
            Log.w(TAG, "the package of the app is not installed", why);
            return "";
        }
    }

    static String getAppVersion(Context context) {
        try {
            String name = context.getPackageManager().getPackageInfo(context.getPackageName(), 0).versionName;
            return name == null ? "" : name;
        } catch (PackageManager.NameNotFoundException why) {
            Log.w(TAG, "the package of the app is not installed", why);
            return "";
        }
    }

    static String getDeviceName() {
        String maker = Build.MANUFACTURER == null ? "" : Build.MANUFACTURER.trim();
        String model = Build.MODEL == null ? "" : Build.MODEL.trim();
        if (maker.isEmpty() || model.toLowerCase(Locale.ROOT).startsWith(maker.toLowerCase(Locale.ROOT))) {
            return model;
        }
        return Character.toUpperCase(maker.charAt(0)) + maker.substring(1) + " " + model;
    }
}
