# Patches

Changes to third-party Go modules that one build applies to its own copy of the module. A folder is named `<module>@<version>` and holds the `.patch` files for that version, applied in name order with `patch -p1` from the root of the module. The module cache, `go.mod` and `go.work` are not changed, so every other build takes the module as published.

## modernc.org/libc

`android-x86_64-at-syscalls.patch` makes libc on linux/amd64 issue the `*at`, `*2` and `p*` forms of the system calls that have none on arm64 (`open`, `lstat`, `unlink`, `rename`, `pipe`, `poll`, `dup2` and the rest), as musl does on arm64. Android's seccomp filter kills an app that makes one of the old calls, so without the patch the phone core dies at its first start on Android x86_64: emulators and Chromebooks.

Applied by `make core` in `apps/mobile/notes` to the libc version the module graph selects, in `apps/mobile/notes/build/android`; the Android library is bound against it through a generated `go.work`. `make check_libc` there applies it and runs `cmd/seccompcheck` under a filter that kills those calls; CI runs it when the phone or `patches/` changes.

When `modernc.org/sqlite` brings a newer libc, `make core` and the check stop with the missing version: port the patch into a folder for the new version and remove the old one.

Upstream: [cznic/libc#41](https://gitlab.com/cznic/libc/-/issues/41) fixed `stat` and `lstat` in v1.83.1 ([MR 46](https://gitlab.com/cznic/libc/-/merge_requests/46)). Delete this folder when a libc release no longer makes any of the calls the patch replaces.
