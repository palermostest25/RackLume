#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
#
# racklume-elitech.py — serves the newest reading of an Elitech USB temperature
# logger as JSON, for RackLume's "HTTP / JSON sensor" integration.
#
# Supports both hardware generations:
#   - USB HID ("MSC+HID", e.g. RC-5 246c:9001, RC-5+ 04d8:3005, protocol 0x35/0x54)
#     via /dev/hidraw* (use --device auto to match by USB VID:PID only)
#   - Legacy USB serial (RC-4 / RC-4HC / RC-5) via /dev/serial/by-id/...
#
#   GET /        {"temperature": 29.6, "observedAt": "...", "intervalSec": 900, ...}
#   GET /health  200 when the last read worked
#
# Read-only by construction: every outgoing write is checked against an
# allow-list of read commands (HID opcodes 0x0001/0x0003/0x0005 with length 12;
# serial INIT/DEVINFO/DataHeader/DataBody). It never writes parameters, sets
# the clock, stops recording, or erases memory. Python 3 standard library only.
#
# Safety:
#   - --device auto ONLY matches allow-listed Elitech USB HID VID:PIDs and
#     never touches serial ports.
#   - Any explicit hidraw device is verified against the Elitech VID:PID list.
#   - Any explicit serial port is rejected if another process has it open or a
#     udev symlink names it like a relay/controller.
#
# Usage:
#   racklume-elitech.py --device auto [--listen 0.0.0.0:7659] [--poll 120]
#   racklume-elitech.py --device /dev/serial/by-id/usb-...-port0 [--poll 120]
#
# Serial protocol from elitech-datareader (MIT, Takashi Sasaki).
# HID protocol from public RC-5 / 246c:9001 protocol documentation.

import argparse
import datetime as dt
import glob
import json
import os
import select
import struct
import sys
import termios
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# --- Legacy USB serial protocol (RC-4 / RC-4HC / RC-5) ---

SERIAL_MODELS = {40: "RC-4", 42: "RC-4HC", 50: "RC-5", 51: "RC-5+"}
SERIAL_PAGE = {40: (100, 1), 42: (200, 2), 50: (500, 1), 51: (500, 1)}
SERIAL_WORK = {0: "not started", 1: "recording", 2: "stopped", 3: "delayed start"}

INIT = bytes.fromhex("CC000A00D6")
DEVINFO = bytes.fromhex("CC000600D2")


def checksum(b):
    return b + bytes([sum(b) % 0x100])


def header_req(station):
    return checksum(struct.pack(">BBBB", 0x33, station, 0x01, 0x00))


def body_req(station, page):
    return checksum(struct.pack(">BBBB", 0x33, station, 0x02, page))


def is_read_command(b):
    """Allow-list: only the four serial read requests may be written."""
    if b in (INIT, DEVINFO):
        return True
    return len(b) == 5 and b[0] == 0x33 and b[2] in (0x01, 0x02) and checksum(b[:4]) == b


def unpack_serial_time(b):
    try:
        return dt.datetime(*struct.unpack(">h5b", b))
    except (ValueError, struct.error):
        return None


class SerialPort:
    """Raw 115200 8N1 serial port via termios; leaves HUPCL as it was."""

    def __init__(self, path, timeout=5.0):
        self.path, self.timeout = path, timeout
        self.fd = os.open(path, os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
        a = termios.tcgetattr(self.fd)
        a[0] = 0
        a[1] = 0
        a[2] = (a[2] & termios.HUPCL) | termios.CS8 | termios.CREAD | termios.CLOCAL
        a[3] = 0
        a[4] = a[5] = termios.B115200
        a[6][termios.VMIN], a[6][termios.VTIME] = 0, 0
        termios.tcsetattr(self.fd, termios.TCSANOW, a)
        termios.tcflush(self.fd, termios.TCIOFLUSH)

    def talk(self, req, n):
        if not is_read_command(req):
            raise RuntimeError("refusing to send a non-read command")
        os.write(self.fd, req)
        out = b""
        end = time.monotonic() + self.timeout
        while len(out) < n:
            left = end - time.monotonic()
            if left <= 0:
                raise TimeoutError("logger sent %d of %d bytes" % (len(out), n))
            r, _, _ = select.select([self.fd], [], [], left)
            if r:
                out += os.read(self.fd, n - len(out))
        return out

    def close(self):
        os.close(self.fd)
        time.sleep(0.5)


def read_serial_logger(path):
    """One serial conversation: handshake, device info, newest record."""
    p = SerialPort(path)
    try:
        p.talk(INIT, 3)
    finally:
        p.close()
    p = SerialPort(path)
    try:
        info = p.talk(DEVINFO, 160)
    finally:
        p.close()
    f = struct.unpack(">1sB1sB1s3shh7sb7sbbh7s100s10sbbbbbhh1sb1s", info)
    station, model, interval, upper, lower = f[1], f[3], f[5], f[6] / 10, f[7] / 10
    work, start, count = f[9], unpack_serial_time(f[10]), f[13]
    serial = f[16].split(b"\0")[0].decode("ascii", "replace").strip()
    unit = "F" if f[20] == 0x13 else "C"
    ivl = struct.unpack(">3b", interval)
    interval_s = ivl[0] * 3600 + ivl[1] * 60 + ivl[2]
    out = {
        "model": SERIAL_MODELS.get(model, "model %d" % model),
        "serial": serial or None,
        "station": station,
        "transport": "serial",
        "status": SERIAL_WORK.get(work, "unknown"),
        "recording": work == 1,
        "recordCount": count,
        "intervalSec": interval_s or None,
        "upperLimit": upper,
        "lowerLimit": lower,
        "unit": unit,
        "temperature": None,
        "humidity": None,
        "observedAt": None,
    }
    if count <= 0 or model not in SERIAL_PAGE or start is None:
        return out
    page_size, per = SERIAL_PAGE[model]
    p = SerialPort(path)
    try:
        hdr = p.talk(header_req(station), 11)
    finally:
        p.close()
    count = struct.unpack(">1sh7sb", hdr)[1] or count
    pages = -(-count * per // page_size)
    last = pages - 1
    n = page_size if (last + 1) * page_size <= count * per else (count * per) % page_size
    p = SerialPort(path)
    try:
        body = p.talk(body_req(station, last), n * 2 + 2)
    finally:
        p.close()
    recs = struct.unpack(">1s" + "h" * n + "b", body)[1:-1]
    when = start + dt.timedelta(seconds=interval_s * (count - 1))
    if model == 42:
        out["temperature"], out["humidity"] = recs[-2] / 10, recs[-1] / 10
    else:
        out["temperature"] = recs[-1] / 10
    if unit == "F" and out["temperature"] is not None:
        out["temperature"] = round((out["temperature"] - 32) * 5 / 9, 1)
        out["unit"] = "C"
    out["observedAt"] = when.astimezone().isoformat()
    return out


# --- USB HID protocol (246c:9001 FMSH MSC+HID, 04d8:3005 RC-5+) ---

HID_ALLOWLIST = {
    ("246C", "9001"),  # FMSH MSC+HID (RC-5 / RC-5+ / temp-humidity loggers)
    ("04D8", "3005"),  # Microchip HID (older RC-5+)
}
HID_MODELS = {
    0x0040: "RC-4",
    0x0042: "RC-4HC",
    0x0050: "RC-5",
    0x0051: "RC-5+",
    0x0052: "RC-51",
    0x0053: "RC-51H",
    0x0134: "Elitech T/H (0x0134)",
}
HID_READ_OPS = (0x0001, 0x0003, 0x0005)
HID_ACK_PREFIX = bytes.fromhex("33CC000C010000000000000C")
HID_PREAMBLE = (
    (0x03, 0x0000, 0x30),
    (0x03, 0x0030, 0x30),
    (0x03, 0x0060, 0x30),
    (0x03, 0x0090, 0x08),
    (0x03, 0x0098, 0x34),
    (0x03, 0x00CC, 0x30),
    (0x05, 0x0000, 0x20),
    (0x05, 0x0070, 0x10),
    (0x05, 0x0080, 0x30),
    (0x05, 0x00B0, 0x30),
    (0x05, 0x00E0, 0x30),
    (0x05, 0x0110, 0x30),
    (0x05, 0x0140, 0x30),
    (0x05, 0x0020, 0x30),
    (0x05, 0x0050, 0x20),
    (0x03, 0x012C, 0x30),
    (0x03, 0x00FD, 0x30),
)


def hid_read_frame(op, offset, count):
    """Build a 64-byte zero-padded read-only HID request frame."""
    if op not in HID_READ_OPS:
        raise RuntimeError("refusing non-read HID opcode 0x%04x" % op)
    hdr = bytes([
        0x33, 0xCC, 0x00, 0x0C,
        op & 0xFF, (op >> 8) & 0xFF,
        0x00,
        (offset >> 8) & 0xFF, offset & 0xFF, (offset >> 16) & 0xFF,
        count & 0xFF,
    ])
    pkt = hdr + bytes([sum(hdr) & 0xFF])
    return pkt + bytes(64 - len(pkt))


def is_hid_read_frame(pkt):
    """Allow-list: only 12-byte read frames (op 1, 3, or 5) padded to 64 bytes."""
    if len(pkt) != 64 or pkt[:3] != b"\x33\xCC\x00" or pkt[3] != 0x0C:
        return False
    op = pkt[4] | (pkt[5] << 8)
    if op not in HID_READ_OPS:
        return False
    if (sum(pkt[:11]) & 0xFF) != pkt[11]:
        return False
    return pkt[12:] == bytes(52)


def parse_hid_uevent(text):
    d = {}
    for line in text.splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            d[k.strip()] = v.strip()
    parts = d.get("HID_ID", "").split(":")
    if len(parts) == 3:
        return parts[1][-4:].upper(), parts[2][-4:].upper(), d
    return None, None, d


def hid_vid_pid(hidraw_name, sys_root="/sys"):
    uev_path = os.path.join(sys_root, "class", "hidraw", hidraw_name, "device", "uevent")
    try:
        text = open(uev_path, "r", encoding="utf-8", errors="replace").read()
    except OSError:
        return None, None, {}
    return parse_hid_uevent(text)


def find_hid_logger(sys_root="/sys", dev_root="/dev"):
    for path in sorted(glob.glob(os.path.join(sys_root, "class", "hidraw", "hidraw*"))):
        name = os.path.basename(path)
        vid, pid, _ = hid_vid_pid(name, sys_root=sys_root)
        if (vid, pid) in HID_ALLOWLIST:
            return os.path.join(dev_root, name)
    return None


def decode_hid_datetime(b):
    if len(b) < 7 or all(x == 0 for x in b[:7]) or all(x == 0xFF for x in b[:7]):
        return None
    if any(b[i] == 0xFF for i in (0, 1, 3, 4, 5, 6)):
        return None
    try:
        return dt.datetime(2000 + b[0], b[1], b[3], b[4], b[5], b[6])
    except ValueError:
        return None


def decode_hid_capacity_count(b, protocol):
    if len(b) < 10 or b[0:4] == b"\xff\xff\xff\xff":
        return None, None
    if b[0:2] == b"\xff\xff" and b[2:4] != b"\xff\xff":
        cap = struct.unpack(">H", b[2:4])[0]
    else:
        cap = struct.unpack(">I", b[0:4])[0]
    if protocol >= 0x24:
        if b[4:8] == b"\xff\xff\xff\xff":
            return None, None
        cnt = struct.unpack(">I", b[4:8])[0]
    else:
        if b[6:8] == b"\xff\xff":
            return None, None
        cnt = struct.unpack(">H", b[6:8])[0]
    if cnt > cap:
        return None, None
    return cap, cnt


def decode_hid_record_8(b, protocol):
    if len(b) != 8 or b == b"\xff" * 8:
        return None
    b0, b1, b2, b3, b4, b5, b6, b7 = b
    flags = (b0 & 0x3F) if protocol >= 0x35 else b0
    second = (b1 >> 2) & 0x3F
    year = 2000 + (b2 & 0x7F)
    month = ((b3 & 0x07) << 1) | ((b2 >> 7) & 1)
    day = (b3 >> 3) & 0x1F
    hour = b4 & 0x1F
    minute = b6 & 0x3F
    try:
        ts = dt.datetime(year, month, day, hour, minute, second)
    except ValueError:
        return None
    if flags & 0x02:
        return {"status": "pause", "time": ts}
    if flags & 0x04:
        return {"status": "stop", "time": ts}
    if protocol < 0x35 and (flags & 0x80):
        return {"status": "error", "time": ts}
    raw = (b5 << 3) | (b4 >> 5)
    if protocol >= 0x23:
        raw |= ((b1 >> 1) & 1) << 11
    temp = raw / 10.0
    if flags & 0x08:
        temp = -temp
    hum = None
    if protocol < 0x35:
        hraw = (b6 >> 6) | (b7 << 2)
        if hraw:
            hum = hraw / 10.0
            if flags & 0x40:
                hum = -hum
    return {"status": "measurement", "time": ts, "temperature": round(temp, 1), "humidity": hum}


def decode_hid_tenths_record(hi, lo):
    v = (hi << 8) | lo
    if v == 0xFFFF:
        return None
    mag = (v & 0x0FFF) / 10.0
    return round(-mag if (v & 0x1000) else mag, 1)


def decode_hid_record_4(b, started_at, index, interval_s):
    if len(b) != 4 or b == b"\xff\xff\xff\xff":
        return None
    temp = decode_hid_tenths_record(b[0], b[1])
    if temp is None:
        return None
    hum = decode_hid_tenths_record(b[2], b[3])
    ts = (started_at + dt.timedelta(seconds=interval_s * index)) if (started_at and interval_s) else None
    return {"status": "measurement", "time": ts, "temperature": temp, "humidity": hum}


def align_observed_at(record_time, device_time, host_now):
    """Map the logger's record timestamp onto host time using its own live clock.

    This handles loggers whose internal clock is in a different timezone or has
    drifted, without ever writing to the logger.
    """
    if record_time is None:
        return None, None
    skew = None
    if device_time is not None:
        host_naive = host_now.replace(tzinfo=None)
        skew = int(round((device_time - host_naive).total_seconds()))
        delta = (device_time - record_time).total_seconds()
        if -60 <= delta <= 7 * 86400:
            obs = host_now - dt.timedelta(seconds=max(0.0, delta))
            return obs.isoformat(), skew
    return record_time.astimezone(host_now.tzinfo).isoformat(), skew


class HidPort:
    """Raw 64-byte report I/O on /dev/hidrawN with read-only enforcement."""

    def __init__(self, path):
        self.fd = os.open(path, os.O_RDWR | os.O_NONBLOCK)

    def drain(self):
        while True:
            try:
                if not os.read(self.fd, 64):
                    break
            except BlockingIOError:
                break

    def write(self, pkt):
        if not is_hid_read_frame(pkt):
            raise RuntimeError("refusing to send a non-read HID frame")
        os.write(self.fd, pkt)

    def read_report(self, timeout):
        end = time.monotonic() + timeout
        while True:
            left = end - time.monotonic()
            if left <= 0:
                return None
            r, _, _ = select.select([self.fd], [], [], min(0.35, left))
            if r:
                return os.read(self.fd, 64)

    def get(self, op, offset, length, timeout=1.0):
        self.drain()
        self.write(hid_read_frame(op, offset, length))
        end = time.monotonic() + timeout
        while True:
            left = end - time.monotonic()
            if left <= 0:
                raise TimeoutError("HID timeout op=0x%02x off=0x%x" % (op, offset))
            buf = self.read_report(left)
            if not buf or len(buf) < 12 or buf[:3] != b"\x33\xCC\x00":
                continue
            frame_len = buf[3]
            if frame_len < 12 or frame_len > len(buf):
                continue
            if (sum(buf[:frame_len - 1]) & 0xFF) != buf[frame_len - 1]:
                continue
            if buf[4] != (op & 0xFF):
                continue
            roff = (buf[9] << 16) | (buf[7] << 8) | buf[8]
            rn = buf[10]
            if 11 + rn > frame_len - 1:
                continue
            data = buf[11:11 + rn]
            if roff <= offset and offset + length <= roff + rn:
                return data[offset - roff:offset - roff + length]
            if roff == offset:
                return data
        return b""

    def close(self):
        os.close(self.fd)


def read_hid_logger(path, port_factory=HidPort, now_fn=None, sleep_fn=time.sleep):
    """Read identity, state, and newest measurement from a USB HID Elitech logger."""
    host_now = now_fn() if now_fn else dt.datetime.now().astimezone()
    p = port_factory(path)
    try:
        ident = p.get(0x03, 0x0000, 14)
        proto = p.get(0x03, 0x0094, 2)[1]
        model_code = struct.unpack(">H", ident[0:2])[0]
        serial = ident[2:14].split(b"\0")[0].decode("ascii", "replace").strip()

        cap = cnt = None
        for attempt in range(3):
            cc = p.get(0x03, 0x0042, 10)
            cap, cnt = decode_hid_capacity_count(cc, proto)
            if cnt is not None:
                break
            if attempt < 2:
                sleep_fn(0.06)

        ivl_raw = p.get(0x03, 0x004C, 2)
        if ivl_raw == b"\xff\xff":
            blk = p.get(0x03, 0x0030, 0x30)
            if len(blk) >= 0x1E:
                ivl_raw = blk[0x1C:0x1E]
        ivl_u16 = struct.unpack(">H", ivl_raw)[0] if len(ivl_raw) == 2 else 0
        interval_s = (ivl_u16 * 10) if 0 < ivl_u16 < 0xFFFF else None

        flags_blk = p.get(0x03, 0x0020, 8)
        unit = "F" if (len(flags_blk) >= 2 and (flags_blk[1] & 0x08)) else "C"
        battery = None
        if len(flags_blk) >= 8 and flags_blk[7] != 0xFF:
            battery = flags_blk[7] & 0x0F

        dev_time = decode_hid_datetime(p.get(0x03, 0x0088, 7))
        host_now = now_fn() if now_fn else dt.datetime.now().astimezone()

        recording = None
        started_at = None
        try:
            st0 = p.get(0x05, 0x0000, 0x20)
            if len(st0) >= 15:
                recording = st0[0] == 1
                started_at = decode_hid_datetime(st0[8:15])
        except TimeoutError:
            pass

        out = {
            "model": HID_MODELS.get(model_code, "Elitech 0x%04x" % model_code),
            "serial": serial or None,
            "protocol": "0x%02x" % proto,
            "transport": "hid",
            "status": "recording" if recording else ("idle" if recording is False else "unknown"),
            "recording": recording,
            "recordCount": cnt,
            "capacity": cap,
            "intervalSec": interval_s,
            "battery": battery,
            "unit": unit,
            "temperature": None,
            "humidity": None,
            "observedAt": None,
            "recordTime": None,
            "deviceTime": dev_time.isoformat() if dev_time else None,
            "clockSkewSec": None,
        }

        if cnt and cnt > 0:
            p.drain()
            for op, off, n in HID_PREAMBLE:
                p.write(hid_read_frame(op, off, n))
                p.read_report(1.0)
                sleep_fn(0.08)

            last_page = ((cnt - 1) // 6) * 6
            chosen = None
            for page_off in (last_page, max(0, last_page - 6)):
                p.write(hid_read_frame(0x01, page_off, 6))
                end = time.monotonic() + 1.5
                data_pkt = None
                while time.monotonic() < end:
                    buf = p.read_report(end - time.monotonic())
                    if not buf or len(buf) != 64 or buf[:3] != b"\x33\xCC\x00" or buf[4] != 0x01:
                        continue
                    if buf[:12] == HID_ACK_PREFIX and buf[12:] == bytes(52):
                        continue
                    data_pkt = buf
                    break
                if data_pkt is None:
                    if page_off == last_page:
                        raise TimeoutError("no data report for record offset %d" % page_off)
                    break
                valid = min(6, cnt - page_off)
                frame_len = data_pkt[3]
                payload_len = max(0, frame_len - 12)
                four_byte = (payload_len == 24) or (model_code == 0x0134 and payload_len < 48)
                for i in range(valid - 1, -1, -1):
                    if four_byte:
                        rec = decode_hid_record_4(data_pkt[11 + 4 * i:15 + 4 * i], started_at, page_off + i, interval_s)
                    else:
                        rec = decode_hid_record_8(data_pkt[11 + 8 * i:19 + 8 * i], proto)
                    if rec and rec["status"] == "measurement":
                        chosen = rec
                        break
                if chosen is not None or page_off == 0:
                    break

            sleep_fn(0.05)
            try:
                p.get(0x03, 0x0000, 14, timeout=0.75)
                p.get(0x03, 0x0094, 2, timeout=0.75)
            except TimeoutError:
                pass

            if chosen is not None:
                temp = chosen["temperature"]
                if unit == "F" and temp is not None:
                    temp = round((temp - 32) * 5 / 9, 1)
                    out["unit"] = "C"
                out["temperature"] = temp
                out["humidity"] = chosen.get("humidity")
                rtime = chosen.get("time")
                if rtime is not None:
                    out["recordTime"] = rtime.isoformat()
                    obs, skew = align_observed_at(rtime, dev_time, host_now)
                    out["observedAt"] = obs
                    out["clockSkewSec"] = skew
        return out
    finally:
        p.close()


# --- Safety checks & dispatch ---

def is_hid_path(path):
    real = os.path.realpath(path)
    return os.path.basename(real).startswith("hidraw")


def check_port(path):
    if path == "auto":
        return
    real = os.path.realpath(path)
    for d in ("/dev", "/dev/serial/by-id", "/dev/serial/by-path"):
        try:
            names = os.listdir(d)
        except OSError:
            continue
        for name in names:
            full = os.path.join(d, name)
            if os.path.islink(full) and os.path.realpath(full) == real and any(w in name.lower() for w in ("relay", "control")):
                sys.exit("refusing %s: it is also %s, which looks like a controller, not a logger" % (path, full))
    if is_hid_path(real):
        vid, pid, _ = hid_vid_pid(os.path.basename(real))
        if (vid, pid) not in HID_ALLOWLIST:
            sys.exit("refusing %s: HID VID:PID %s:%s is not an allow-listed Elitech logger" % (path, vid, pid))
    for pid_str in os.listdir("/proc"):
        if not pid_str.isdigit() or int(pid_str) == os.getpid():
            continue
        try:
            for fd in os.listdir("/proc/%s/fd" % pid_str):
                if os.path.realpath("/proc/%s/fd/%s" % (pid_str, fd)) == real:
                    sys.exit("refusing %s: process %s already has it open" % (path, pid_str))
        except OSError:
            continue


def read_logger(device_arg):
    if device_arg == "auto":
        path = find_hid_logger()
        if not path:
            raise FileNotFoundError("no allow-listed Elitech USB HID logger attached")
        return read_hid_logger(path)
    if is_hid_path(device_arg):
        real = os.path.realpath(device_arg)
        vid, pid, _ = hid_vid_pid(os.path.basename(real))
        if (vid, pid) not in HID_ALLOWLIST:
            raise PermissionError("refusing %s: VID:PID %s:%s not allow-listed" % (device_arg, vid, pid))
        return read_hid_logger(real)
    return read_serial_logger(device_arg)


STATE = {"ok": False, "error": "not read yet", "readAt": None}
LOCK = threading.Lock()


def poller(device_arg, every):
    global STATE
    while True:
        try:
            r = read_logger(device_arg)
            r.update(ok=True, error=None)
        except Exception as e:
            r = {"ok": False, "error": str(e) or e.__class__.__name__}
        r["readAt"] = dt.datetime.now().astimezone().isoformat()
        with LOCK:
            if not r["ok"]:
                r = {**{k: v for k, v in STATE.items() if k not in ("ok", "error", "readAt")}, **r}
            STATE = r
        time.sleep(every)


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        with LOCK:
            s = dict(STATE)
        p = self.path.split("?")[0]
        if p == "/health":
            code = 200 if s.get("ok") else 503
            body = b"ok\n" if s.get("ok") else ((s.get("error") or "").encode() + b"\n")
            ctype = "text/plain"
        elif p == "/":
            code, body, ctype = 200, json.dumps(s).encode(), "application/json"
        else:
            code, body, ctype = 404, b"not found\n", "text/plain"
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


def main():
    ap = argparse.ArgumentParser(description="Serve an Elitech USB logger's newest reading as JSON (read-only).")
    ap.add_argument("--device", default="auto", help="'auto' (HID VID:PID match), /dev/hidraw*, or /dev/serial/by-id/...")
    ap.add_argument("--listen", default="0.0.0.0:7659")
    ap.add_argument("--poll", type=int, default=120, help="seconds between reads (min 30)")
    ap.add_argument("--once", action="store_true", help="read once, print JSON, exit")
    a = ap.parse_args()
    check_port(a.device)
    if a.once:
        print(json.dumps(read_logger(a.device), indent=2))
        return
    threading.Thread(target=poller, args=(a.device, max(30, a.poll)), daemon=True).start()
    host, port = a.listen.rsplit(":", 1)
    ThreadingHTTPServer((host, int(port)), Handler).serve_forever()


if __name__ == "__main__":
    main()
