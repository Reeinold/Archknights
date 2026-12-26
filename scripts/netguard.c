#define _GNU_SOURCE
#include <dlfcn.h>
#include <errno.h>
#include <netdb.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <stddef.h>
#include <string.h>
#include <sys/socket.h>

/*
 * Lightweight socket & DNS resilience shim loaded into the Proton/Wine Linux
 * host processes via LD_PRELOAD.
 *
 * 1. Prevents Arknights from freezing on WiFi AP roams / lag:
 *    - Arch Linux defaults: tcp_syn_retries=6 (~127s connect stall) and
 *      tcp_retries2=15 (~15 min half-open stall when WiFi IP changes mid-session).
 *    - Setting bounded TCP_SYNCNT, TCP_USER_TIMEOUT, and SO_KEEPALIVE on new
 *      SOCK_STREAM sockets lets dead connections fail cleanly with ETIMEDOUT in
 *      ~12s instead of hanging Unity/WinHTTP/AliyunSLS threads indefinitely,
 *      so Arknights' built-in Reconnect UI recovers immediately.
 *
 * 2. Prevents "Verification failed (code 400)" on dual-stack IPv4/IPv6 ISPs:
 *    - Yostar Auth (en-sdk-api.yostarplat.com) is IPv4-only while Arknights
 *      game servers (as/gs.arknights.global on Cloudflare) serve dual-stack
 *      IPv6. Mixing IPv4 auth tokens with rotating Linux IPv6 privacy addresses
 *      causes intermittent HTTP 400 verification failures on login/re-entry.
 *    - Preferring IPv4 (AF_INET) in getaddrinfo() for external AF_UNSPEC lookups
 *      (with automatic fallback to AF_UNSPEC for IPv6-only hosts) keeps auth
 *      and game traffic on the same IPv4 stack.
 */

static int (*real_socket_fn)(int, int, int) = NULL;
static int (*real_getaddrinfo_fn)(const char *, const char *,
                                  const struct addrinfo *,
                                  struct addrinfo **) = NULL;

__attribute__((constructor))
static void netguard_init(void) {
    if (!real_socket_fn) {
        real_socket_fn = dlsym(RTLD_NEXT, "socket");
    }
    if (!real_getaddrinfo_fn) {
        real_getaddrinfo_fn = dlsym(RTLD_NEXT, "getaddrinfo");
    }
}

int socket(int domain, int type, int protocol) {
    if (!real_socket_fn) {
        real_socket_fn = dlsym(RTLD_NEXT, "socket");
    }
    int fd = real_socket_fn(domain, type, protocol);
    if (fd >= 0 && (domain == AF_INET || domain == AF_INET6) && (type & 0xf) == SOCK_STREAM) {
        int saved = errno;
        int ka = 1;
        int syncnt = 3;       /* ~15s max SYN retry (resilient to bursty WiFi loss, 8x faster than 127s default) */
        int idle = 5;
        int intvl = 3;
        int cnt = 3;
        unsigned int uto = 12000; /* 12s retransmit timeout for dead AP connections */

        (void)setsockopt(fd, SOL_SOCKET, SO_KEEPALIVE, &ka, sizeof(ka));
        (void)setsockopt(fd, IPPROTO_TCP, TCP_SYNCNT, &syncnt, sizeof(syncnt));
        (void)setsockopt(fd, IPPROTO_TCP, TCP_USER_TIMEOUT, &uto, sizeof(uto));
        (void)setsockopt(fd, IPPROTO_TCP, TCP_KEEPIDLE, &idle, sizeof(idle));
        (void)setsockopt(fd, IPPROTO_TCP, TCP_KEEPINTVL, &intvl, sizeof(intvl));
        (void)setsockopt(fd, IPPROTO_TCP, TCP_KEEPCNT, &cnt, sizeof(cnt));
        errno = saved;
    }
    return fd;
}

int getaddrinfo(const char *node, const char *service,
                const struct addrinfo *hints,
                struct addrinfo **res) {
    if (!real_getaddrinfo_fn) {
        real_getaddrinfo_fn = dlsym(RTLD_NEXT, "getaddrinfo");
    }
    if (node && node[0] && (!hints || hints->ai_family == AF_UNSPEC)) {
        struct addrinfo v4_hints;
        if (hints) {
            v4_hints = *hints;
        } else {
            memset(&v4_hints, 0, sizeof(v4_hints));
        }
        v4_hints.ai_family = AF_INET;
        int rc = real_getaddrinfo_fn(node, service, &v4_hints, res);
        if (rc == 0 && res && *res) {
            return 0;
        }
    }
    return real_getaddrinfo_fn(node, service, hints, res);
}
