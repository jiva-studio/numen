package md.numen.notes;

import android.content.Context;
import android.util.Log;

import androidx.annotation.NonNull;
import androidx.work.Worker;
import androidx.work.WorkerParameters;

import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/** SuspendWorker runs until the suspend queued before it on the lifecycle executor ends; it never calls the core. */
public class SuspendWorker extends Worker {

    private static final String TAG = "NumenCore";
    private static final long WAIT_SECONDS = 30;

    public SuspendWorker(@NonNull Context context, @NonNull WorkerParameters params) {
        super(context, params);
    }

    @NonNull
    @Override
    public Result doWork() {
        try {
            NumenCorePlugin.LIFECYCLE_EXECUTOR.submit(() -> { }).get(WAIT_SECONDS, TimeUnit.SECONDS);
        } catch (InterruptedException why) {
            Thread.currentThread().interrupt();
        } catch (ExecutionException | TimeoutException why) {
            Log.w(TAG, "the suspend did not end in time", why);
        }
        return Result.success();
    }
}
