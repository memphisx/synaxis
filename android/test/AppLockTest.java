package io.github.memphisx.synaxis;

public class AppLockTest {
    public static void main(String[] args) {
        AppLock lock = new AppLock(false);
        lock.enter();
        if (lock.locked() || !lock.verified(lock.begin(), true)) throw new AssertionError();
        long pending = lock.begin();
        lock.leave();
        if (!lock.locked() || lock.verified(pending, true)) throw new AssertionError();
        lock.enter();
        if (lock.verified(pending, true) || lock.verified(lock.begin(), false)) throw new AssertionError();
        long current = lock.begin();
        if (!lock.verified(current, true) || lock.locked() || lock.verified(current, false)) throw new AssertionError();
        if (!lock.verified(lock.begin(), false)) throw new AssertionError();
        lock.leave();
        if (lock.locked() || !new AppLock(true).locked()) throw new AssertionError();
    }
}
