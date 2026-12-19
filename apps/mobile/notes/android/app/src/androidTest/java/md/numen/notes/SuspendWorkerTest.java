package md.numen.notes;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;
import static org.junit.Assume.assumeTrue;

import android.content.Context;
import android.os.Build;
import android.os.SystemClock;
import androidx.lifecycle.Lifecycle;
import androidx.test.core.app.ActivityScenario;
import androidx.test.ext.junit.runners.AndroidJUnit4;
import androidx.test.platform.app.InstrumentationRegistry;
import androidx.work.Configuration;
import androidx.work.ListenableWorker.Result;
import androidx.work.OutOfQuotaPolicy;
import androidx.work.WorkInfo;
import androidx.work.WorkManager;
import androidx.work.impl.WorkManagerImpl;
import androidx.work.impl.model.WorkSpec;
import androidx.work.impl.model.WorkSpecDao;
import androidx.work.testing.TestWorkerBuilder;
import androidx.work.testing.WorkManagerTestInitHelper;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;

/** Runs on an emulator or a device: the job is a WorkManager request of the app. */
@RunWith(AndroidJUnit4.class)
public class SuspendWorkerTest {
    private static final String SUSPEND_WORK = "md.numen.notes.suspend";

    private Context context;
    private ExecutorService runner;

    @Before
    public void setUp() throws Exception {
        context = InstrumentationRegistry.getInstrumentation().getTargetContext();
        WorkManagerTestInitHelper.initializeTestWorkManager(
                context,
                new Configuration.Builder().build(),
                WorkManagerTestInitHelper.ExecutorsMode.PRESERVE_EXECUTORS);
        runner = Executors.newSingleThreadExecutor();
        waitForLifecycleExecutor();
    }

    @After
    public void tearDown() {
        runner.shutdownNow();
        WorkManagerTestInitHelper.closeWorkDatabase();
    }

    @Test
    public void leavingTheScreenEnqueuesOneExpeditedSuspendRequest() throws Exception {
        assumeTrue(Build.VERSION.SDK_INT >= Build.VERSION_CODES.S);

        try (ActivityScenario<MainActivity> scenario = ActivityScenario.launch(MainActivity.class)) {
            scenario.moveToState(Lifecycle.State.CREATED);

            List<WorkInfo> requests = getSuspendRequests();
            assertEquals(1, requests.size());
            WorkInfo request = requests.get(0);
            assertEquals(SuspendWorker.class.getName(), request.getWorkerClassName());
            WorkSpec spec = readWorkSpec(request);
            assertTrue(spec.expedited);
            assertEquals(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST, spec.outOfQuotaPolicy);
        }
    }

    @Test
    public void aSecondLeaveReplacesTheFirstRequest() throws Exception {
        assumeTrue(Build.VERSION.SDK_INT >= Build.VERSION_CODES.S);

        // A suspend that is still running keeps the first job waiting when the app leaves again.
        CountDownLatch suspendMayEnd = new CountDownLatch(1);
        NumenCorePlugin.LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                suspendMayEnd.await();
            } catch (InterruptedException why) {
                Thread.currentThread().interrupt();
            }
        });
        try {
            List<WorkInfo> first = openAndLeave();
            assertEquals(1, first.size());

            List<WorkInfo> second = openAndLeave();

            assertEquals(1, second.size());
            assertNotEquals(first.get(0).getId(), second.get(0).getId());
        } finally {
            suspendMayEnd.countDown();
        }
    }

    private List<WorkInfo> openAndLeave() throws Exception {
        try (ActivityScenario<MainActivity> scenario = ActivityScenario.launch(MainActivity.class)) {
            scenario.moveToState(Lifecycle.State.CREATED);
            return getSuspendRequests();
        }
    }

    @Test
    public void leavingTheScreenBeforeAndroid12EnqueuesNothing() throws Exception {
        assumeTrue(Build.VERSION.SDK_INT < Build.VERSION_CODES.S);

        try (ActivityScenario<MainActivity> scenario = ActivityScenario.launch(MainActivity.class)) {
            scenario.moveToState(Lifecycle.State.CREATED);

            assertTrue(getSuspendRequests().isEmpty());
        }
    }

    @Test
    public void theWorkerEndsOnlyAfterTheSuspendQueuedBeforeIt() throws Exception {
        CountDownLatch suspendMayEnd = new CountDownLatch(1);
        List<String> ended = Collections.synchronizedList(new ArrayList<>());
        NumenCorePlugin.LIFECYCLE_EXECUTOR.execute(() -> {
            try {
                suspendMayEnd.await();
            } catch (InterruptedException why) {
                Thread.currentThread().interrupt();
            }
            ended.add("suspend");
        });
        SuspendWorker worker = createWorker();

        Future<Result> result = runner.submit(() -> {
            Result done = worker.doWork();
            ended.add("worker");
            return done;
        });
        try {
            result.get(500, TimeUnit.MILLISECONDS);
            fail("the worker ended while the suspend before it was still running");
        } catch (TimeoutException expected) {
            // The worker still waits for the suspend.
        } finally {
            suspendMayEnd.countDown();
        }

        assertEquals(Result.success(), result.get(5, TimeUnit.SECONDS));
        assertEquals(Arrays.asList("suspend", "worker"), ended);
    }

    @Test
    public void theWorkerEndsAtOnceWhenNothingIsQueued() throws Exception {
        SuspendWorker worker = createWorker();

        long startedAt = SystemClock.elapsedRealtime();
        Result result = worker.doWork();

        assertEquals(Result.success(), result);
        assertTrue(SystemClock.elapsedRealtime() - startedAt < 1000);
    }

    private SuspendWorker createWorker() {
        return TestWorkerBuilder.from(context, SuspendWorker.class, runner).build();
    }

    private List<WorkInfo> getSuspendRequests() throws Exception {
        return WorkManager.getInstance(context).getWorkInfosForUniqueWork(SUSPEND_WORK).get(5, TimeUnit.SECONDS);
    }

    // WorkInfo does not say whether a request is expedited, so the test reads the stored request. Its database
    // extends Room's RoomDatabase, which is not on the test compile classpath, hence the reflective call.
    private WorkSpec readWorkSpec(WorkInfo request) throws Exception {
        Object database = WorkManagerImpl.getInstance(context).getWorkDatabase();
        WorkSpecDao specs = (WorkSpecDao) database.getClass().getMethod("workSpecDao").invoke(database);
        return specs.getWorkSpec(request.getId().toString());
    }

    // A suspend queued by an earlier leave of this process would hold the worker.
    private static void waitForLifecycleExecutor() throws Exception {
        NumenCorePlugin.LIFECYCLE_EXECUTOR.submit(() -> { }).get(30, TimeUnit.SECONDS);
    }
}
