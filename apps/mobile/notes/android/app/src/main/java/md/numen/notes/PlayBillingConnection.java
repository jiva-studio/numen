package md.numen.notes;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;
import md.numen.notes.PlayBillingMapping.Failure;

/**
 * PlayBillingConnection makes the first connection to Google Play at the first request and holds the requests until it
 * is there. From then on the library reconnects by itself, so every later report about the connection is ignored.
 *
 * <p>Each attempt has a number and a client of its own: a report that comes late from an ended client carries an old
 * number and changes nothing.
 */
final class PlayBillingConnection {

    /** Client is the billing client of one attempt. */
    interface Client {
        /** Makes a client and connects it; the end of the attempt is reported to finish or fail with its number. */
        void start(int attempt);

        void end();
    }

    private enum State { IDLE, CONNECTING, CONNECTED }

    private record PendingRequest(Runnable request, Consumer<Failure> onFailure) {}

    private final Client client;
    private final List<PendingRequest> pendingRequests = new ArrayList<>();
    private State state = State.IDLE;
    private int attempt;

    PlayBillingConnection(Client client) {
        this.client = client;
    }

    /** Runs the request once connected, or gives onFailure why the connection was not made. */
    void run(Runnable request, Consumer<Failure> onFailure) {
        if (state == State.CONNECTED) {
            request.run();
            return;
        }
        pendingRequests.add(new PendingRequest(request, onFailure));
        if (state == State.IDLE) {
            state = State.CONNECTING;
            attempt++;
            client.start(attempt);
        }
    }

    void finish(int finishedAttempt) {
        if (!isConnecting(finishedAttempt)) {
            return;
        }
        state = State.CONNECTED;
        for (PendingRequest pending : takePendingRequests()) {
            pending.request().run();
        }
    }

    void fail(int failedAttempt, Failure failure) {
        if (isConnecting(failedAttempt)) {
            close(failure);
        }
    }

    /** Ends the client, connected or not. */
    void close(Failure failure) {
        if (state == State.IDLE) {
            return;
        }
        state = State.IDLE;
        client.end();
        for (PendingRequest pending : takePendingRequests()) {
            pending.onFailure().accept(failure);
        }
    }

    private boolean isConnecting(int reportedAttempt) {
        return state == State.CONNECTING && reportedAttempt == attempt;
    }

    private List<PendingRequest> takePendingRequests() {
        List<PendingRequest> taken = new ArrayList<>(pendingRequests);
        pendingRequests.clear();
        return taken;
    }
}
