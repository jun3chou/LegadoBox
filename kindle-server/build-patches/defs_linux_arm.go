// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syscall

const (
	SYS_FCNTL = 55
	SYS_EPOLL_CTL = 251
	// Use SYS_epoll_wait (252) instead of SYS_epoll_pwait (346):
	// Go's runtime/internal/syscall.EpollWait passes sigmask=0, sigsetsize=0,
	// making SYS_epoll_wait semantically identical on 32-bit ARM Linux (2.6..6.x),
	// while avoiding ENOSYS (38) on KPW1's Linux 2.6.31 kernel where syscall 346 is sys_ni_syscall.
	SYS_EPOLL_PWAIT   = 252
	SYS_EPOLL_CREATE1 = 357
	SYS_EPOLL_PWAIT2  = 441

	EPOLLIN       = 0x1
	EPOLLOUT      = 0x4
	EPOLLERR      = 0x8
	EPOLLHUP      = 0x10
	EPOLLRDHUP    = 0x2000
	EPOLLET       = 0x80000000
	EPOLL_CLOEXEC = 0x80000
	EPOLL_CTL_ADD = 0x1
	EPOLL_CTL_DEL = 0x2
	EPOLL_CTL_MOD = 0x3
)

type EpollEvent struct {
	Events uint32
	_pad   uint32
	Data   [8]byte // to match amd64
}
