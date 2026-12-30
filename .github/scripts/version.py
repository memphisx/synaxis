"""Calculate the next stable Synaxis version from reachable release tags."""
import re
import subprocess

TAG = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
HEADER = re.compile(r"([a-z]+)(?:\([^)\n]+\))?(!)?: .+")


def next_tag(previous, messages):
    bump = 0
    for message in messages:
        header = HEADER.fullmatch(message.partition("\n")[0])
        if not header:
            continue
        kind, breaking = header.groups()
        if breaking or re.search(r"^BREAKING[ -]CHANGE: \S", message, re.M):
            bump = 3
            break
        bump = max(bump, {"feat": 2, "fix": 1, "perf": 1}.get(kind, 0))
    if not bump:
        return ""
    if previous is None:
        return "v0.1.0"
    version = list(previous)
    version[-bump] += 1
    for i in range(1, bump):
        version[-i] = 0
    return "v" + ".".join(map(str, version))


def git(*args):
    return subprocess.check_output(["git", *args], encoding="utf8")


if __name__ == "__main__":
    tags = git("tag", "--merged", "HEAD", "--list", "v*").splitlines()
    previous = max((tuple(map(int, m.groups())) for tag in tags
                    if (m := TAG.fullmatch(tag))), default=None)
    revision = "HEAD" if previous is None else "v%d.%d.%d..HEAD" % previous
    print(next_tag(previous, git("log", "--no-merges", "-z", "--format=%B",
                                 revision).split("\0")))
