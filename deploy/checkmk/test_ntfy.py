# SPDX-License-Identifier: MIT
import importlib.machinery
import importlib.util
import os
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
LOADER = importlib.machinery.SourceFileLoader("cmk_ntfy", os.path.join(HERE, "ntfy"))
SPEC = importlib.util.spec_from_loader("cmk_ntfy", LOADER)
ntfy = importlib.util.module_from_spec(SPEC)
LOADER.exec_module(ntfy)


def ev(state, ntype="PROBLEM", out="Temperature: 83.0 C", service="Temperature Zone 0", host="proxmox", what="SERVICE"):
    return {"what": what, "ntype": ntype, "host": host, "service": service, "state": state, "output": out}


class TestNtfyCoolSoak(unittest.TestCase):
    def test_cold_then_crosses_notifies_once_then_suppresses_fluctuations(self):
        st = {}
        t = 10000.0
        # 1. Cold for a while, then crosses into WARNING -> MUST NOTIFY
        act, payload = ntfy.process_event(st, ev("WARNING"), t, soak_sec=1800)
        self.assertEqual(act, "send")
        self.assertIn("PROBLEM", payload[5])

        # 2. Dips to OK 2 minutes later -> deferred, NO noisy OK ping
        act, _ = ntfy.process_event(st, ev("OK", "RECOVERY", "Temperature: 80.0 C"), t + 120, soak_sec=1800)
        self.assertEqual(act, "skip")

        # 3. Crosses back into WARNING 5 minutes later (only OK for 5m < 30m) -> SUPPRESSED
        act, reason = ntfy.process_event(st, ev("WARNING"), t + 420, soak_sec=1800)
        self.assertEqual(act, "skip")
        self.assertIn("suppressed fluctuation", reason)

        # 4. Dips to OK again, then crosses again 20 minutes later (< 30m) -> SUPPRESSED
        act, _ = ntfy.process_event(st, ev("OK", "RECOVERY", "Temperature: 79.0 C"), t + 600, soak_sec=1800)
        self.assertEqual(act, "skip")
        act, _ = ntfy.process_event(st, ev("WARNING"), t + 600 + 1200, soak_sec=1800)
        self.assertEqual(act, "skip")

        # 5. Escalates to CRITICAL during the same episode -> MUST NOTIFY escalation
        act, payload = ntfy.process_event(st, ev("CRITICAL", out="Temperature: 93.0 C"), t + 2000, soak_sec=1800)
        self.assertEqual(act, "send")
        self.assertIn("escalated", payload[5])

        # 6. Fluctuates CRITICAL -> OK (10m) -> CRITICAL -> SUPPRESSED
        act, _ = ntfy.process_event(st, ev("OK", "RECOVERY"), t + 2100, soak_sec=1800)
        self.assertEqual(act, "skip")
        act, _ = ntfy.process_event(st, ev("CRITICAL"), t + 2700, soak_sec=1800)
        self.assertEqual(act, "skip")

    def test_cool_for_soak_window_resets_and_flushes_recovery(self):
        st = {}
        t = 10000.0
        act, _ = ntfy.process_event(st, ev("WARNING"), t, soak_sec=1800)
        self.assertEqual(act, "send")
        # Fluctuate once
        ntfy.process_event(st, ev("OK", "RECOVERY"), t + 60, soak_sec=1800)
        ntfy.process_event(st, ev("WARNING"), t + 180, soak_sec=1800)
        # Now genuinely cools down
        ntfy.process_event(st, ev("OK", "RECOVERY", "Temperature: 66.0 C"), t + 300, soak_sec=1800)

        # After 20 minutes: not ready yet
        sends = ntfy.flush_recoveries(st, t + 300 + 1200, soak_sec=1800, live_fn=lambda *_: (0, "Temperature: 65.0 C"))
        self.assertEqual(sends, [])

        # After 30 minutes, if live state is non-OK (soft spike), do NOT flush recovery & reset ok_since
        sends = ntfy.flush_recoveries(st, t + 300 + 1800, soak_sec=1800, live_fn=lambda *_: (1, "Temperature: 82.5 C"))
        self.assertEqual(sends, [])
        self.assertFalse(st["proxmox::Temperature Zone 0"]["pending_recovery"])

        # Cools down again and stays genuinely OK for full 30m
        ntfy.process_event(st, ev("OK", "RECOVERY", "Temperature: 65.0 C"), t + 3000, soak_sec=1800)
        sends = ntfy.flush_recoveries(st, t + 3000 + 1800, soak_sec=1800, live_fn=lambda *_: (0, "Temperature: 64.0 C"))
        self.assertEqual(len(sends), 1)
        self.assertIn("steady 30m", sends[0][6])
        self.assertIn("suppressed 1 fluctuation", sends[0][6])

    def test_cross_after_long_ok_notifies_even_before_cron_flush(self):
        st = {}
        t = 10000.0
        act, _ = ntfy.process_event(st, ev("WARNING"), t, soak_sec=1800)
        self.assertEqual(act, "send")
        ntfy.process_event(st, ev("OK", "RECOVERY"), t + 60, soak_sec=1800)
        # 45 minutes later (cron didn't even run yet), crosses again -> MUST NOTIFY!
        act, _ = ntfy.process_event(st, ev("WARNING"), t + 60 + 2700, soak_sec=1800)
        self.assertEqual(act, "send")


if __name__ == "__main__":
    unittest.main()
