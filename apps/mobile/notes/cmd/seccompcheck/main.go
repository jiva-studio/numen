//go:build linux && amd64

// Command seccompcheck kills itself on the x86_64 system calls that Android's app filter refuses, then works through
// modernc.org/libc: SQLite in a temporary folder and each libc function that makes one of those calls on stock libc.
// `make check_libc` runs it against the libc the Android build takes; with stock libc it dies of SIGSYS.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
	"modernc.org/libc"
	_ "modernc.org/sqlite"
)

func main() {
	dir, err := os.MkdirTemp("", "seccompcheck")
	if err != nil {
		fail("temporary folder", err)
	}
	refuseLegacySyscalls()
	checkSQLite(dir)
	checkLibc(dir)
	if _, err := fmt.Fprintln(os.Stdout, "ok"); err != nil {
		fail("output", err)
	}
}

// refuseLegacySyscalls installs, on every thread of the process, a filter that kills it on a refused system call.
func refuseLegacySyscalls() {
	// The x86_64 numbers of open, stat, lstat, poll, access, pipe, select, dup2, pause, fork, rename, mkdir, rmdir,
	// creat, link, unlink, symlink, readlink, chmod, chown, lchown, mknod, epoll_create, inotify_init, epoll_wait,
	// signalfd and eventfd. Android allows open, stat and readlink on x86_64; the check refuses them too.
	refused := [...]uint32{2, 4, 6, 7, 21, 22, 23, 33, 34, 57, 82, 83, 84, 85, 86, 87, 88, 89, 90, 92, 94, 133, 213, 253, 232, 282, 284}
	const (
		loadWord, jumpIfEqual, ret = 0x20, 0x15, 0x06
		auditArchAMD64             = 0xc000003e
		allow, killProcess         = 0x7fff0000, 0x80000000
		n                          = uint8(len(refused))
	)
	prog := []unix.SockFilter{
		{Code: loadWord, K: 4},
		{Code: jumpIfEqual, Jf: n + 1, K: auditArchAMD64},
		{Code: loadWord, K: 0},
	}
	toKill := n
	for _, nr := range refused {
		prog = append(prog, unix.SockFilter{Code: jumpIfEqual, Jt: toKill, K: nr})
		toKill--
	}
	prog = append(prog, unix.SockFilter{Code: ret, K: allow}, unix.SockFilter{Code: ret, K: killProcess})
	fprog := unix.SockFprog{Len: uint16(n) + 5, Filter: &prog[0]}
	// no_new_privs is set on the calling thread, and the filter is installed from the same thread, which then syncs
	// it to the others.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		fail("no_new_privs", err)
	}
	_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&fprog)))
	if errno != 0 {
		fail("seccomp filter", errno)
	}
}

func checkSQLite(dir string) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "t.db")+"?_pragma=journal_mode(WAL)")
	if err != nil {
		fail("sqlite open", err)
	}
	statements := []string{
		"create table t(a int); insert into t values(1),(2); begin; insert into t values(3); commit",
		"pragma journal_mode=DELETE; create table u(b); drop table u; vacuum",
	}
	for _, s := range statements {
		if _, err := db.ExecContext(ctx, s); err != nil {
			fail("sqlite exec", err)
		}
	}
	var sum int
	if err := db.QueryRowContext(ctx, "select sum(a) from t").Scan(&sum); err != nil {
		fail("sqlite sum", err)
	}
	expect("sqlite sum", sum == 6)
	if err := db.Close(); err != nil {
		fail("sqlite close", err)
	}
}

func checkLibc(dir string) {
	tls := libc.NewTLS()
	var pinner runtime.Pinner
	defer pinner.Unpin()
	path := func(name string) uintptr {
		p, err := libc.CString(filepath.Join(dir, name))
		if err != nil {
			fail("path", err)
		}
		return p
	}
	sub, file, hard, moved, soft, fifo := path("d"), path("f"), path("g"), path("h"), path("s"), path("p")
	// An owner of -1 leaves the owner as it is.
	uid, gid := ^libc.Tuid_t(0), ^libc.Tgid_t(0)
	st := pin[libc.Tstat](&pinner)
	buf := pin[[unix.PathMax]byte](&pinner)
	fds := pin[[2]int32](&pinner)
	pfd := pin[libc.Tpollfd](&pinner)
	tv := pin[libc.Ttimeval](&pinner)
	ev := pin[[16]byte](&pinner)

	expect("mkdir", libc.Xmkdir(tls, sub, 0o700) == 0)
	expect("rmdir", libc.Xrmdir(tls, sub) == 0)
	created := libc.Xcreat(tls, file, 0o600)
	expect("creat", created >= 0 && libc.Xclose(tls, created) == 0)
	expect("chmod", libc.Xchmod(tls, file, 0o640) == 0)
	expect("access", libc.Xaccess(tls, file, unix.R_OK) == 0)
	expect("chown", libc.Xchown(tls, file, uid, gid) == 0)
	expect("link", libc.Xlink(tls, file, hard) == 0)
	expect("rename", libc.Xrename(tls, hard, moved) == 0)
	expect("unlink", libc.Xunlink(tls, moved) == 0)
	expect("symlink", libc.Xsymlink(tls, file, soft) == 0)
	n := libc.Xreadlink(tls, soft, getAddress(buf), unix.PathMax)
	expect("readlink", n > 0 && string(buf[:n]) == filepath.Join(dir, "f"))
	expect("lchown", libc.Xlchown(tls, soft, uid, gid) == 0)
	expect("lstat", libc.Xlstat(tls, soft, getAddress(st)) == 0 && st.Fst_mode&unix.S_IFMT == unix.S_IFLNK)
	expect("stat", libc.Xstat(tls, soft, getAddress(st)) == 0 && st.Fst_mode&unix.S_IFMT == unix.S_IFREG)
	expect("mknod", libc.Xmknod(tls, fifo, unix.S_IFIFO|0o600, 0) == 0)

	expect("pipe", libc.Xpipe(tls, getAddress(fds)) == 0)
	expect("dup2 onto itself", libc.Xdup2(tls, fds[0], fds[0]) == fds[0])
	expect("dup2 onto a closed descriptor", libc.Xdup2(tls, fds[1], 100) == 100)
	*pfd = libc.Tpollfd{Ffd: 100, Fevents: unix.POLLOUT}
	expect("poll", libc.Xpoll(tls, getAddress(pfd), 1, 0) == 1)
	expect("select", libc.Xselect(tls, 0, 0, 0, 0, getAddress(tv)) == 0)
	ep := libc.Xepoll_create(tls, 1)
	expect("epoll_create", ep >= 0)
	expect("epoll_wait", libc.Xepoll_wait(tls, ep, getAddress(ev), 1, 0) == 0)
	expect("inotify_init", libc.Xinotify_init(tls) >= 0)
}

// pin allocates a T that keeps its address while libc writes to it.
func pin[T any](p *runtime.Pinner) *T {
	v := new(T)
	p.Pin(v)
	return v
}

func getAddress[T any](v *T) uintptr {
	return uintptr(unsafe.Pointer(v))
}

func expect(step string, ok bool) {
	if !ok {
		fail(step, errors.New("unexpected result"))
	}
}

func fail(step string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", step, err)
	os.Exit(2)
}
