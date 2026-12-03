import json
import sys
import tempfile
import unittest
from datetime import datetime
from pathlib import Path

PIPELINE_DIR = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(PIPELINE_DIR / "phase1_runner"))
sys.path.insert(0, str(PIPELINE_DIR / "worker-py"))

import runner  # noqa: E402


class TestPhase1Runner(unittest.TestCase):
    def test_active_window_same_day_and_midnight_crossing(self):
        tz = runner.get_timezone("Asia/Seoul")
        windows = runner.parse_active_windows("01:00-07:00,23:00-02:00")

        # 01:30 is inside 01:00-07:00 (with 10m jitter -> 01:10-07:00)
        dt_inside = datetime(2026, 12, 3, 1, 30, tzinfo=tz)
        self.assertTrue(runner.is_in_active_window(dt_inside, windows, start_jitter_minutes=10))

        # 00:30 is inside midnight-crossing 23:00-02:00
        dt_midnight = datetime(2026, 12, 3, 0, 30, tzinfo=tz)
        self.assertTrue(runner.is_in_active_window(dt_midnight, windows, start_jitter_minutes=0))

        # 15:00 is outside all windows
        dt_outside = datetime(2026, 12, 3, 15, 0, tzinfo=tz)
        self.assertFalse(runner.is_in_active_window(dt_outside, windows, start_jitter_minutes=0))

    def test_rate_limit_detection(self):
        self.assertTrue(runner.detect_rate_limit("", "Error: 429 Too Many Requests"))
        self.assertTrue(runner.detect_rate_limit("Session limit reached", ""))
        self.assertFalse(runner.detect_rate_limit('{"ok": true}', ""))

    def test_pid_lock_acquire_and_release(self):
        with tempfile.TemporaryDirectory() as tmp:
            lock_file = Path(tmp) / ".runner.lock"
            self.assertTrue(runner.acquire_lock(lock_file))
            self.assertTrue(lock_file.exists())
            # Same PID is alive, so second acquire must fail
            self.assertFalse(runner.acquire_lock(lock_file))
            runner.release_lock(lock_file)
            self.assertFalse(lock_file.exists())


if __name__ == "__main__":
    unittest.main()
