# SPDX-License-Identifier: MIT
import datetime as dt
import importlib.util
import os
import struct
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SPEC = importlib.util.spec_from_file_location("racklume_elitech", os.path.join(HERE, "racklume-elitech.py"))
el = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(el)


class FakeHidPort:
    """In-memory mock of an Elitech 246c:9001 protocol 0x35 logger."""

    def __init__(self, _path):
        self.writes = []
        self.queue = []
        self.closed = False

    def drain(self):
        self.queue.clear()

    def _reply(self, op, off, data):
        hdr = bytes([
            0x33, 0xCC, 0x00, 12 + len(data),
            op & 0xFF, (op >> 8) & 0xFF, 0x00,
            (off >> 8) & 0xFF, off & 0xFF, (off >> 16) & 0xFF,
            len(data),
        ]) + data
        pkt = hdr + bytes([sum(hdr) & 0xFF])
        return pkt + bytes(64 - len(pkt))

    def write(self, pkt):
        if not el.is_hid_read_frame(pkt):
            raise RuntimeError("refusing to send a non-read HID frame")
        self.writes.append(pkt)
        op = pkt[4] | (pkt[5] << 8)
        off = (pkt[9] << 16) | (pkt[7] << 8) | pkt[8]
        n = pkt[10]
        if op == 0x03:
            if off == 0x00 and n == 14:
                self.queue.append(self._reply(3, 0x00, bytes.fromhex("0050454645323534313034393031")))
            elif off == 0x94 and n == 2:
                self.queue.append(self._reply(3, 0x94, bytes.fromhex("0035")))
            elif off == 0x42 and n == 10:
                self.queue.append(self._reply(3, 0x42, bytes.fromhex("ffff7d0000002aa6ffff")))
            elif off == 0x4C and n == 2:
                self.queue.append(self._reply(3, 0x4C, bytes.fromhex("005a")))
            elif off == 0x20 and n == 8:
                self.queue.append(self._reply(3, 0x20, bytes.fromhex("f9a600ffe0c713ff")))
            elif off == 0x88 and n == 7:
                self.queue.append(self._reply(3, 0x88, bytes.fromhex("1a0c000e14301c")))
            else:
                self.queue.append(self._reply(3, off, bytes(n)))
        elif op == 0x05:
            if off == 0x00 and n == 0x20:
                self.queue.append(self._reply(5, 0x00, bytes([1]) + bytes(31)))
            else:
                self.queue.append(self._reply(5, off, bytes(n)))
        elif op == 0x01:
            # First send an ACK-only report, then the real 6-record data packet
            self.queue.append(el.HID_ACK_PREFIX + bytes(52))
            recs = (
                bytes.fromhex("c0241a76f42402fa")
                + bytes.fromhex("c0241a76f42411fa")
                + bytes.fromhex("c0241a76342520fa")
                + bytes.fromhex("c0241a7614252ffa")
                + b"\xff" * 16
            )
            self.queue.append(self._reply(1, off, recs))

    def read_report(self, _timeout):
        return self.queue.pop(0) if self.queue else None

    def get(self, op, offset, length, timeout=1.0):
        self.drain()
        self.write(el.hid_read_frame(op, offset, length))
        buf = self.read_report(timeout)
        return buf[11:11 + buf[10]]

    def close(self):
        self.closed = True


class TestElitech(unittest.TestCase):
    def test_hid_allowlist_blocks_writes(self):
        # SetParameter (0x0004), FormatCommand (0x02C0), StopCommand (0x03C0) must be rejected
        for bad_op in (0x0004, 0x02C0, 0x03C0):
            with self.assertRaises(RuntimeError):
                el.hid_read_frame(bad_op, 0, 1)
            hdr = bytes([0x33, 0xCC, 0x00, 0x0D, bad_op & 0xFF, bad_op >> 8, 0, 0, 0, 0, 1, 0])
            pkt = hdr + bytes([sum(hdr) & 0xFF])
            pkt += bytes(64 - len(pkt))
            self.assertFalse(el.is_hid_read_frame(pkt))

        for good_op in (0x0001, 0x0003, 0x0005):
            pkt = el.hid_read_frame(good_op, 0x0042, 10)
            self.assertEqual(len(pkt), 64)
            self.assertTrue(el.is_hid_read_frame(pkt))

    def test_serial_allowlist_blocks_writes(self):
        self.assertTrue(el.is_read_command(el.INIT))
        self.assertTrue(el.is_read_command(el.DEVINFO))
        self.assertTrue(el.is_read_command(el.header_req(1)))
        self.assertTrue(el.is_read_command(el.body_req(1, 0)))
        self.assertFalse(el.is_read_command(bytes.fromhex("3301030037")))

    def test_decode_8byte_record(self):
        r = el.decode_hid_record_8(bytes.fromhex("c0241a7614252ffa"), 0x35)
        self.assertEqual(r["status"], "measurement")
        self.assertEqual(r["temperature"], 29.6)
        self.assertEqual(r["time"], dt.datetime(2026, 12, 14, 20, 47, 9))

    def test_decode_4byte_record_negative(self):
        r = el.decode_hid_record_4(bytes.fromhex("100501e0"), dt.datetime(2026, 12, 14, 10, 0, 0), 3, 600)
        self.assertEqual(r["temperature"], -0.5)
        self.assertEqual(r["humidity"], 48.0)
        self.assertEqual(r["time"], dt.datetime(2026, 12, 14, 10, 30, 0))

    def test_align_observed_at_handles_clock_skew(self):
        tz = dt.timezone(dt.timedelta(hours=8))
        host_now = dt.datetime(2026, 12, 15, 11, 48, 28, tzinfo=tz)
        dev_time = dt.datetime(2026, 12, 14, 20, 48, 28)
        rec_time = dt.datetime(2026, 12, 14, 20, 47, 9)
        obs, skew = el.align_observed_at(rec_time, dev_time, host_now)
        self.assertEqual(obs, "2026-12-15T11:47:09+08:00")
        self.assertEqual(skew, -15 * 3600)

    def test_end_to_end_fake_hid_read(self):
        tz = dt.timezone(dt.timedelta(hours=8))
        now = dt.datetime(2026, 12, 15, 11, 48, 28, tzinfo=tz)
        port_holder = []

        def factory(path):
            p = FakeHidPort(path)
            port_holder.append(p)
            return p

        out = el.read_hid_logger("/dev/hidraw0", port_factory=factory, now_fn=lambda: now, sleep_fn=lambda _s: None)
        self.assertTrue(port_holder[0].closed)
        self.assertEqual(out["model"], "RC-5")
        self.assertEqual(out["serial"], "EFE254104901")
        self.assertEqual(out["protocol"], "0x35")
        self.assertEqual(out["recordCount"], 10918)
        self.assertEqual(out["capacity"], 32000)
        self.assertEqual(out["intervalSec"], 900)
        self.assertEqual(out["temperature"], 29.6)
        self.assertEqual(out["observedAt"], "2026-12-15T11:47:09+08:00")
        self.assertTrue(out["recording"])


if __name__ == "__main__":
    unittest.main()
