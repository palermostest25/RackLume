"""Constants for RackLume."""

from datetime import timedelta

DOMAIN = "racklume"
SCAN_INTERVAL = timedelta(seconds=30)
STATUSES = ["ok", "warning", "critical", "stale", "offline", "unknown"]
