"""Diagnostics for RackLume."""

from __future__ import annotations

from typing import Any

from homeassistant.components.diagnostics import async_redact_data
from homeassistant.const import CONF_TOKEN, CONF_URL
from homeassistant.core import HomeAssistant

from .coordinator import RackLumeConfigEntry


async def async_get_config_entry_diagnostics(
    hass: HomeAssistant, entry: RackLumeConfigEntry
) -> dict[str, Any]:
    """Return the entry and the last payload, without the access token."""
    return {
        "entry": async_redact_data(dict(entry.data), {CONF_TOKEN, CONF_URL}),
        "last_update_success": entry.runtime_data.last_update_success,
        "status": entry.runtime_data.data,
    }
