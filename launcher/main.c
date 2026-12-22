/* PS4 payload entry point: prepare the process, then hand control to the
 * Go program kept in /data/tailscale/. Built as a small ELF so that the
 * console's ELF loader (9021) can start it and the multi-megabyte Go image
 * can live next to it as a plain file. */

#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <errno.h>
#include <unistd.h>

#include <sys/mman.h>

#include <ps4/kernel.h>

#include "goload.h"
#include "report.h"

#ifndef GO_IMAGE_PATH
#define GO_IMAGE_PATH "/data/tailscale/orbistunnel.go"
#endif

/* How many OS threads may run Go code at once. The PS4 has 8 logical
 * cores, but this is a background service and games need them more. */
#ifndef GO_MAXPROCS
#define GO_MAXPROCS "4"
#endif

/* Keep the Go heap well clear of what games need: collect at half the
 * default growth and ask the runtime to stay under a soft 128 MiB cap. */
#ifndef GO_GC
#define GO_GC "50"
#endif
#ifndef GO_MEMLIMIT
#define GO_MEMLIMIT "128MiB"
#endif

/* The name payload managers show for this process (ELF loaders name every
 * payload "payload.elf"). The build passes the payload's file name. */
#ifndef PROCESS_NAME
#define PROCESS_NAME "orbistunnel.elf"
#endif

#include <fcntl.h>
#include <sys/stat.h>

/* The console's ELF loader cannot load multi-megabyte payloads, so the Go
 * program is kept as a plain file in /data and mapped here at runtime. */
static int
load_go_image(const char *path, uint8_t **image, size_t *size) {
  struct stat st;
  int fd = open(path, O_RDONLY);
  uint8_t *buf = MAP_FAILED;
  size_t off = 0;

  if (fd < 0) {
    report_fail("launcher: cannot open %s: %s", path, strerror(errno));
    return -1;
  }
  if (fstat(fd, &st) || st.st_size <= 0) {
    report_fail("launcher: cannot stat %s", path);
    close(fd);
    return -1;
  }
  buf = mmap(0, (size_t)st.st_size, PROT_READ | PROT_WRITE,
             MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (buf == MAP_FAILED) {
    report_fail("launcher: no memory for %s (%zu bytes)", path, (size_t)st.st_size);
    close(fd);
    return -1;
  }
  while (off < (size_t)st.st_size) {
    ssize_t n = read(fd, buf + off, (size_t)st.st_size - off);
    if (n <= 0) {
      report_fail("launcher: short read of %s at %zu", path, off);
      close(fd);
      munmap(buf, (size_t)st.st_size);
      return -1;
    }
    off += (size_t)n;
  }
  close(fd);
  *image = buf;
  *size = (size_t)st.st_size;
  return 0;
}

#define SYS_rtprio_thread 466
#define RTP_LOOKUP 0
#define RTP_SET 1
#define RTP_PRIO_REALTIME 2 /* round-robin */
#define RTP_PRIO_NORMAL 3   /* time-sharing */
#define PS5_PRIO_DEFAULT 700
#define PS5_PRIO_LOWEST 767

struct rtprio {
  unsigned short type;
  unsigned short prio;
};

static long
raw_syscall3(long n, long a, long b, long c) {
  unsigned char failed;
  __asm__ volatile("syscall; setc %1"
                   : "+a"(n), "=&q"(failed)
                   : "D"(a), "S"(b), "d"(c)
                   : "rcx", "r11", "cc", "memory");
  return failed ? -n : n;
}

/* Payload threads start as FIFO threads at the PS4's default priority (class
 * 10, priority 700; lower numbers run first, 767 is the lowest). A FIFO
 * thread that never blocks is never descheduled, so a busy loop on every core
 * freezes the whole console.
 *
 * Before any Go thread exists, move to the time-sharing class at the lowest
 * priority, where nothing this process does can keep the system's own threads
 * off the CPU. Threads created later inherit the setting. The kernel ignores
 * priorities outside its own range without reporting an error, so the result
 * is read back. Round-robin at the lowest priority is the fallback.
 *
 * With the "high" priority setting the process instead becomes round-robin
 * at the default priority: it then competes with games on equal terms, but
 * equal-priority round-robin threads take turns, so even then a thread that
 * never blocks cannot shut the others out. */
static int
high_priority_requested(void) {
  char buf[16] = {0};
  FILE *f = fopen("/data/tailscale/priority", "r");

  if (!f) {
    return 0;
  }
  fgets(buf, sizeof(buf), f);
  fclose(f);
  return !strncmp(buf, "high", 4);
}

static int
leave_realtime_class(void) {
  static const struct rtprio choices[] = {
      {RTP_PRIO_REALTIME, PS5_PRIO_DEFAULT}, /* only with the "high" setting */
      {RTP_PRIO_NORMAL, PS5_PRIO_LOWEST},
      {RTP_PRIO_REALTIME, PS5_PRIO_LOWEST},
  };
  struct rtprio before = {0}, after = {0};
  int ok = 0;

  raw_syscall3(SYS_rtprio_thread, RTP_LOOKUP, 0, (long)&before);
  for (size_t i = high_priority_requested() ? 0 : 1; i < sizeof(choices) / sizeof(choices[0]) && !ok; i++) {
    struct rtprio want = choices[i];
    long setrc = raw_syscall3(SYS_rtprio_thread, RTP_SET, 0, (long)&want);
    long lookrc = raw_syscall3(SYS_rtprio_thread, RTP_LOOKUP, 0, (long)&after);
#ifdef GOLOAD_DEBUG
    fprintf(stderr, "launcher: rtprio try %u/%u -> set=%ld lookup=%ld now=%u/%u\n",
            want.type, want.prio, setrc, lookrc, after.type, after.prio);
#else
    (void)setrc; (void)lookrc;
#endif
    ok = after.type == choices[i].type && after.prio == choices[i].prio;
  }
#ifdef GOLOAD_DEBUG
  fprintf(stderr, "launcher: scheduling class %u/%u -> %u/%u\n", before.type, before.prio, after.type, after.prio);
#else
  (void)before;
#endif
  return ok ? 0 : -1;
}

#ifdef GOLOAD_WATCHDOG
#include <pthread.h>
#include <signal.h>

/* Test builds only: kill the process after a fixed time, from a thread the Go
 * scheduler knows nothing about, so that a hung test cannot outlive its
 * welcome. */
static void *
watchdog_main(void *arg) {
  sleep(GOLOAD_WATCHDOG);
  static const char msg[] = "launcher: watchdog expired, killing the process\n";
  write(2, msg, sizeof(msg) - 1);
  kill(getpid(), SIGKILL);
  return 0;
}

static void
start_watchdog(void) {
  sigset_t all, old;
  pthread_t thread;

  /* The thread must never run a Go signal handler, so it starts with every
   * signal blocked. */
  sigfillset(&all);
  pthread_sigmask(SIG_SETMASK, &all, &old);
  pthread_create(&thread, 0, watchdog_main, 0);
  pthread_sigmask(SIG_SETMASK, &old, 0);
}
#endif

int
main(int argc, char **argv) {
  /* The PS4 SDK CRT already raises privileges and the ELF loader leaves the
   * process outside the sandbox. Do not touch the root vnode here: on PS4
   * KERNEL_ADDRESS_ROOTVNODE is the vnode itself, not its address. */

  report_begin();

  if (leave_realtime_class()) {
    /* Without this a runaway goroutine could hang the console, so do not
     * take the chance. */
    report_fail("launcher: could not lower the scheduling priority; not starting, "
                "because a busy daemon could then freeze the console");
    return 1;
  }

#ifdef GOLOAD_WATCHDOG
  start_watchdog();
#endif

  static char *envp[] = {
      "HOME=/data/tailscale",
      "TMPDIR=/data/tailscale/tmp",
      "GOMAXPROCS=" GO_MAXPROCS,
      "GOGC=" GO_GC,
      "GOMEMLIMIT=" GO_MEMLIMIT,
#ifdef GO_DEBUG
      "GODEBUG=" GO_DEBUG,
#endif
      "PS4=1",
      0,
  };

  mkdir("/data/tailscale/tmp", 0755);

  uint8_t *image = 0;
  size_t image_size = 0;
  if (load_go_image(GO_IMAGE_PATH, &image, &image_size)) {
    return 1;
  }
  return goload_run(image, image_size, argv, envp);
}
