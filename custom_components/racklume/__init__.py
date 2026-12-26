"""RackLume: the combined health of a rack, read-only."""

from __future__ import annotations

from homeassistant.const import Platform
from homeassistant.core import HomeAssistant

from .api import RackLumeError
from .coordinator import RackLumeConfigEntry, RackLumeCoordinator, entry_client

PLATFORMS = [Platform.SENSOR]


async def async_setup_entry(hass: HomeAssistant, entry: RackLumeConfigEntry) -> bool:
    """Set up RackLume."""
    coordinator = RackLumeCoordinator(hass, entry)
    await coordinator.async_config_entry_first_refresh()
    entry.runtime_data = coordinator
    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)
    return True


async def async_unload_entry(hass: HomeAssistant, entry: RackLumeConfigEntry) -> bool:
    """Unload RackLume."""
    return await hass.config_entries.async_unload_platforms(entry, PLATFORMS)


async def async_remove_entry(hass: HomeAssistant, entry: RackLumeConfigEntry) -> None:
    """End the session in RackLume, if it can be reached."""
    try:
        await entry_client(hass, entry).logout()
    except RackLumeError:
        pass
