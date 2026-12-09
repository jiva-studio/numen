package md.numen.spike;

import java.util.Objects;
import java.util.function.Consumer;
import java.util.function.Supplier;

/** Holds one core instance per process so recreating the activity reuses it. */
final class CoreHolder<T> {
    private final Supplier<T> factory;
    private T core;

    CoreHolder(Supplier<T> factory) {
        this.factory = Objects.requireNonNull(factory, "factory");
    }

    /** Returns the process-wide core, creating and configuring it on first use. */
    synchronized T get(Consumer<T> configure) {
        if (core == null) {
            T created = Objects.requireNonNull(factory.get(), "core");
            if (configure != null) {
                configure.accept(created);
            }
            core = created;
        }
        return core;
    }
}
