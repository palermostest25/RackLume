"""Polls RackLume."""

from __future__ import annotations

import logging
from typing import Any

import aiohttp
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import CONF_TOKEN, CONF_URL, CONF_VERIFY_SSL
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers.aiohttp_client import async_create_clientsession
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed

from .api import RackLumeAuthError, RackLumeClient, RackLumeError
from .const import DOMAIN, SCAN_INTERVAL

_LOGGER = logging.getLogger(__name__)

type RackLumeConfigEntry = ConfigEntry[RackLumeCoordinator]


def make_client(
    hass: HomeAssistant, url: str, verify_ssl: bool, token: str | None = None
) -> RackLumeClient:
    """Create a client whose HTTP session keeps no cookies of its own."""
    session = async_create_clientsession(
        hass, verify_ssl=verify_ssl, cookie_jar=aiohttp.DummyCookieJar()
    )
    return RackLumeClient(session, url, token)


def entry_client(hass: HomeAssistant, entry: ConfigEntry) -> RackLumeClient:
    """Create the client for a config entry."""
    return make_client(
        hass,
        entry.data[CONF_URL],
        entry.data.get(CONF_VERIFY_SSL, True),
        entry.data.get(CONF_TOKEN),
    )


class RackLumeCoordinator(DataUpdateCoordinator[dict[str, Any]]):
    """Holds the latest status payload."""

    config_entry: RackLumeConfigEntry

    def __init__(self, hass: HomeAssistant, entry: RackLumeConfigEntry) -> None:
        super().__init__(
            hass,
            _LOGGER,
            config_entry=entry,
            name=DOMAIN,
            update_interval=SCAN_INTERVAL,
        )
        self.client = entry_client(hass, entry)
        # Every ID a device is known by, so a merge in RackLume keeps its entity.
        self.by_id: dict[str, dict[str, Any]] = {}

    async def _async_update_data(self) -> dict[str, Any]:
        try:
            data = await self.client.status()
        except RackLumeAuthError as err:
            raise ConfigEntryAuthFailed("RackLume pairing was removed") from err
        except RackLumeError as err:
            raise UpdateFailed(str(err)) from err
        by_id = {a: d for d in data["devices"] for a in d["aliases"]}
        by_id.update({d["id"]: d for d in data["devices"]})
        self.by_id = by_id
        return data
