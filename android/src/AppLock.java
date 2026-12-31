package io.github.memphisx.synaxis;

// A delayed system callback from a previous visit cannot unlock a new visit.
final class AppLock {
    private boolean enabled, visible, locked;
    private long generation;

    AppLock(boolean enabled) {
        this.enabled = enabled;
        locked = enabled;
    }

    boolean locked() { return locked; }
    boolean enabled() { return enabled; }

    void enter() { visible = true; }

    void leave() {
        generation++;
        visible = false;
        locked = enabled;
    }

    long begin() { return ++generation; }

    boolean verified(long attempt, boolean enable) {
        if (!visible || attempt != generation || (locked && !enable)) return false;
        generation++;
        locked = false;
        enabled = enable;
        return true;
    }
}
