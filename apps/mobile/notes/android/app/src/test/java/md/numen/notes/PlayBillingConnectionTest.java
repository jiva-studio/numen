package md.numen.notes;

import static org.junit.Assert.assertEquals;

import java.util.ArrayList;
import java.util.List;
import md.numen.notes.PlayBillingMapping.Failure;
import md.numen.notes.PlayBillingMapping.FailureReason;
import org.junit.Test;

public class PlayBillingConnectionTest {

    private static final Failure LOST = new Failure(FailureReason.NO_CONNECTION, "lost");
    private static final Failure GONE = new Failure(FailureReason.FAILED, "the activity is gone");

    private final List<String> events = new ArrayList<>();
    private final PlayBillingConnection connection = new PlayBillingConnection(new PlayBillingConnection.Client() {
        @Override
        public void start(int attempt) {
            events.add("start " + attempt);
        }

        @Override
        public void end() {
            events.add("end");
        }
    });

    private void run(String name) {
        connection.run(() -> events.add("run " + name), failure -> events.add("reject " + name + ": " + failure.reason() + ", " + failure.detail()));
    }

    private void assertEvents(String... expected) {
        assertEquals(List.of(expected), events);
        events.clear();
    }

    @Test
    public void requestsWaitForOneConnectionAndRunInTheirOrder() {
        run("offers");
        run("purchases");
        assertEvents("start 1");

        connection.finish(1);
        assertEvents("run offers", "run purchases");
    }

    @Test
    public void requestAfterTheFirstConnectionRunsAtOnce() {
        run("offers");
        connection.finish(1);
        events.clear();

        run("purchases");
        assertEvents("run purchases");
    }

    @Test
    public void failedFirstConnectionRejectsEveryWaitingRequestAndEndsTheClient() {
        run("offers");
        run("purchases");
        events.clear();

        connection.fail(1, LOST);
        assertEvents("end", "reject offers: NO_CONNECTION, lost", "reject purchases: NO_CONNECTION, lost");
    }

    @Test
    public void requestAfterAFailedFirstConnectionConnectsANewClient() {
        run("offers");
        connection.fail(1, LOST);
        events.clear();

        run("offers");
        assertEvents("start 2");
        connection.finish(2);
        assertEvents("run offers");
    }

    // The library reports a drop, and the end of each reconnection of its own, to the listener of the first connection.
    @Test
    public void lostConnectionAfterTheFirstIsLeftToTheLibrary() {
        run("purchase");
        connection.finish(1);
        events.clear();

        connection.fail(1, LOST);
        connection.fail(1, LOST);
        connection.finish(1);
        assertEvents();

        run("purchases");
        assertEvents("run purchases");
    }

    @Test
    public void lateReportOfAnEndedClientChangesNothing() {
        run("offers");
        connection.fail(1, LOST);
        events.clear();

        connection.finish(1);
        connection.fail(1, LOST);
        assertEvents();

        run("purchases");
        assertEvents("start 2");
        connection.finish(1);
        connection.fail(1, LOST);
        assertEvents();

        connection.finish(2);
        assertEvents("run purchases");
    }

    @Test
    public void closeRejectsTheWaitingRequestsAndEndsTheClient() {
        run("offers");
        events.clear();

        connection.close(GONE);
        assertEvents("end", "reject offers: FAILED, the activity is gone");

        connection.finish(1);
        assertEvents();
    }

    @Test
    public void closeEndsAConnectedClient() {
        run("offers");
        connection.finish(1);
        events.clear();

        connection.close(GONE);
        assertEvents("end");
    }

    @Test
    public void closeWithoutAClientEndsNone() {
        connection.close(GONE);
        assertEvents();
    }
}
