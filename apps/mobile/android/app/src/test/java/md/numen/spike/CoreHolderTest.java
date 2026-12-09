package md.numen.spike;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertSame;
import static org.junit.Assert.fail;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.Test;

public class CoreHolderTest {

    @Test
    public void recreatingTheActivityKeepsOneCore() {
        AtomicInteger creations = new AtomicInteger();
        AtomicInteger configurations = new AtomicInteger();
        CoreHolder<Object> holder = new CoreHolder<>(() -> {
            creations.incrementAndGet();
            return new Object();
        });

        Object first = holder.get(core -> configurations.incrementAndGet());
        Object second = holder.get(core -> configurations.incrementAndGet());

        assertSame(first, second);
        assertEquals(1, creations.get());
        assertEquals(1, configurations.get());
    }

    @Test
    public void concurrentCallsShareOneCore() throws Exception {
        AtomicInteger creations = new AtomicInteger();
        AtomicInteger configurations = new AtomicInteger();
        CoreHolder<Object> holder = new CoreHolder<>(() -> {
            creations.incrementAndGet();
            return new Object();
        });

        int workers = 8;
        CountDownLatch ready = new CountDownLatch(workers);
        CountDownLatch start = new CountDownLatch(1);
        ExecutorService pool = Executors.newFixedThreadPool(workers);
        try {
            List<Future<Object>> results = new ArrayList<>();
            for (int i = 0; i < workers; i++) {
                results.add(pool.submit(() -> {
                    ready.countDown();
                    start.await();
                    return holder.get(core -> configurations.incrementAndGet());
                }));
            }
            ready.await();
            start.countDown();

            Object first = results.get(0).get();
            for (Future<Object> result : results) {
                assertSame(first, result.get());
            }
        } finally {
            pool.shutdownNow();
        }

        assertEquals(1, creations.get());
        assertEquals(1, configurations.get());
    }

    @Test
    public void failedConfigurationDoesNotCacheCore() {
        AtomicInteger creations = new AtomicInteger();
        CoreHolder<Object> holder = new CoreHolder<>(() -> {
            creations.incrementAndGet();
            return new Object();
        });

        try {
            holder.get(core -> {
                throw new IllegalStateException("key vault unavailable");
            });
            fail("expected configuration failure");
        } catch (IllegalStateException expected) {
            assertEquals("key vault unavailable", expected.getMessage());
        }

        Object first = holder.get(null);
        Object second = holder.get(null);

        assertSame(first, second);
        assertEquals(2, creations.get());
    }
}
