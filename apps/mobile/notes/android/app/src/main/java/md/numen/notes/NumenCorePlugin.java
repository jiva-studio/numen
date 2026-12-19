package md.numen.notes;

import android.Manifest;
import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.util.Log;

import androidx.activity.result.ActivityResult;
import androidx.work.ExistingWorkPolicy;
import androidx.work.OneTimeWorkRequest;
import androidx.work.OutOfQuotaPolicy;
import androidx.work.WorkManager;

import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import org.json.JSONException;

import com.getcapacitor.JSArray;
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
 * NumenCorePlugin starts the Go core and says where the page may reach it. It keeps the recovery words of the identity
 * behind the screen lock and hands them to the share sheet and the clipboard.
 */
@CapacitorPlugin(name = "NumenCore", permissions = {
        @Permission(alias = "microphone", strings = {Manifest.permission.RECORD_AUDIO})
})
public class NumenCorePlugin extends Plugin {

    private static final String TAG = "NumenCore";
    private static final String MICROPHONE = "microphone";
    private static final String MICROPHONE_DENIED = "microphone-denied";
    private static final String SUSPEND_WORK = "md.numen.notes.suspend";

    private static final CoreHolder<core.Core_> CORE_HOLDER = new CoreHolder<>(core.Core::newCore);

    static final ExecutorService LIFECYCLE_EXECUTOR = Executors.newSingleThreadExecutor();

    // The vault of the recovery words is used one step at a time, off the thread that draws.
    private static final ExecutorService WORDS_EXECUTOR = Executors.newSingleThreadExecutor();

    // The step that waits for the screen lock asked on a version before API 30.
    private Runnable afterScreenLock;

    private RecoveryWordsVault wordsVault;
    private final AndroidMicrophone microphone = new AndroidMicrophone();
    private volatile boolean isOnScreen;

    @Override
    public void load() {
        getCore();
        isOnScreen = true;
        Context appContext = getContext().getApplicationContext();
        wordsVault = new RecoveryWordsVault(appContext != null ? appContext : getContext());
    }

    private core.Core_ getCore() {
        return CORE_HOLDER.get(created -> {
            Context appContext = getContext().getApplicationContext();
            created.setKeyVault(new AndroidKeyVault(appContext != null ? appContext : getContext()));
            created.setDeviceName(getDeviceName());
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
                said.put("syncService", core.syncService());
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
                String sourceId = microphone.open(getContext(), getCore().getAudio(), this::reportMicrophoneError);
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

    private void reportMicrophoneError(String sourceId, Exception why) {
        Log.w(TAG, "The microphone stream failed.", why);
        JSObject event = new JSObject();
        event.put("sourceId", sourceId);
        event.put("message", "The microphone stream ended unexpectedly.");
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

    /**
     * Keeps the recovery words behind the screen lock; `isSaved` marks them saved outside the phone. Keeping them asks
     * for no screen lock: only reading them does.
     */
    @PluginMethod
    public void saveRecoveryWords(PluginCall call) {
        String words;
        try {
            words = joinWords(call.getArray("words"));
        } catch (JSONException why) {
            call.reject("the recovery words are not a list of texts", why);
            return;
        }
        boolean isSaved = Boolean.TRUE.equals(call.getBoolean("isSaved", false));
        WORDS_EXECUTOR.execute(() -> {
            try {
                getWordsVault().save(words);
                if (isSaved) {
                    getWordsVault().markSaved();
                }
                call.resolve();
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        });
    }

    @PluginMethod
    public void markRecoveryWordsSaved(PluginCall call) {
        WORDS_EXECUTOR.execute(() -> {
            try {
                getWordsVault().markSaved();
                call.resolve();
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        });
    }

    @PluginMethod
    public void getRecoveryWordsState(PluginCall call) {
        WORDS_EXECUTOR.execute(() -> {
            JSObject state = new JSObject();
            state.put("isKept", getWordsVault().has());
            state.put("isSaved", getWordsVault().isSaved());
            call.resolve(state);
        });
    }

    /** Returns the kept recovery words once the screen lock passed; a phone with no screen lock asks for none. */
    @PluginMethod
    public void readRecoveryWords(PluginCall call) {
        WORDS_EXECUTOR.execute(() -> {
            try {
                if (!getWordsVault().has()) {
                    call.reject("the phone keeps no recovery words");
                    return;
                }
                if (getWordsVault().isLocked()) {
                    askScreenLock(call, () -> resolveWords(call));
                    return;
                }
                resolveWords(call);
            } catch (Exception why) {
                call.reject(why.getMessage(), why);
            }
        });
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

    /** Copies the text marked sensitive and clears the clipboard a minute later. */
    @PluginMethod
    public void copySensitiveText(PluginCall call) {
        String text = call.getString("text", "");
        getActivity().runOnUiThread(() -> {
            try {
                SensitiveClipboard.copy(getContext(), text);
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
        if (result.getResultCode() != Activity.RESULT_OK || passed == null) {
            call.reject("the screen lock did not pass");
            return;
        }
        WORDS_EXECUTOR.execute(passed);
    }

    private RecoveryWordsVault getWordsVault() {
        return wordsVault;
    }

    private void resolveWords(PluginCall call) {
        try {
            JSArray words = new JSArray();
            for (String word : getWordsVault().read().split(" ")) {
                words.put(word);
            }
            JSObject answer = new JSObject();
            answer.put("words", words);
            call.resolve(answer);
        } catch (Exception why) {
            call.reject(why.getMessage(), why);
        }
    }

    private void askScreenLock(PluginCall call, Runnable passed) {
        if (!ScreenLock.isSet(getContext())) {
            WORDS_EXECUTOR.execute(passed);
            return;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getActivity().runOnUiThread(() -> ScreenLock.ask(getActivity(), WORDS_EXECUTOR, new ScreenLock.Answer() {
                @Override
                public void pass() {
                    passed.run();
                }

                @Override
                public void fail(String reason) {
                    call.reject(reason);
                }
            }));
            return;
        }
        Intent confirm = ScreenLock.createConfirmIntent(getContext());
        if (confirm == null) {
            WORDS_EXECUTOR.execute(passed);
            return;
        }
        afterScreenLock = passed;
        getActivity().runOnUiThread(() -> startActivityForResult(call, confirm, "onScreenLockResult"));
    }

    private static String joinWords(JSArray list) throws JSONException {
        if (list == null) {
            throw new JSONException("no words");
        }
        StringBuilder words = new StringBuilder();
        for (int index = 0; index < list.length(); index++) {
            if (index > 0) {
                words.append(' ');
            }
            words.append(list.getString(index).trim());
        }
        return words.toString();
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
