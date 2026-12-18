#!/usr/bin/env python3
import ctypes, os, struct, sys, subprocess
libc = ctypes.CDLL(None, use_errno=True)
print("paranoid", open("/proc/sys/kernel/perf_event_paranoid").read().strip())
# perf_event_attr: type u32, size u32, config u64, ... flags at offset 40 (bit0 disabled, bit1 inherit, bit5 exclude_kernel? bit5 = exclude_kernel? )
attr = bytearray(128)
struct.pack_into("IIQ", attr, 0, 0, 128, 1)  # HARDWARE, size, INSTRUCTIONS
flags = (1 << 1) | (1 << 5) | (1 << 6)  # inherit, exclude_kernel, exclude_hv
struct.pack_into("Q", attr, 40, flags)
buf = ctypes.create_string_buffer(bytes(attr), 128)
fd = libc.syscall(298, buf, 0, -1, -1, 0)
if fd < 0:
    print("perf_event_open failed errno", ctypes.get_errno(), os.strerror(ctypes.get_errno()))
    sys.exit(0)
subprocess.run(["/tmp/cal", "1"])
print("instructions", struct.unpack("Q", os.read(fd, 8))[0])
subprocess.run(["/tmp/cal", "1"])
print("instructions", struct.unpack("Q", os.read(fd, 8))[0])
