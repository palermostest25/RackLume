"""Set up RackLume by pairing, like a wall display."""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Mapping
from typing import Any

import voluptuous as vol
from homeassistant.config_entries import (
    SOURCE_REAUTH,
    SOURCE_RECONFIGURE,
    ConfigFlow,
    ConfigFlowResult,
)
from homeassistant.const import CONF_TOKEN, CONF_URL, CONF_VERIFY_SSL

from .api import (
    RackLumeAuthError,
    RackLumeClient,
    RackLumeError,
    RackLumeUnsupported,
    normalize_url,
)
from .const import DOMAIN
from .coordinator import make_client

_LOGGER = logging.getLogger(__name__)


class RackLumeConfigFlow(ConfigFlow, domain=DOMAIN):
    """Handle the config flow."""

    VERSION = 1

    _client: RackLumeClient
    _verify_ssl = True
    _title = "RackLume"
    _code = ""
    _token: str | None = None
    _wait: asyncio.Task[str | None] | None = None

    async def _connect(self, url: str, token: str | None) -> str | None:
        """Check the server. Returns an error key; sets _token if it works."""
        self._token = None
        self._client = make_client(self.hass, url, self._verify_ssl, token)
        try:
            info = await self._client.info()
            if info["setupRequired"]:
                return "setup_required"
            self._title = info["siteName"] or "RackLume"
            await self._client.status()
        except RackLumeAuthError:
            return "pair"
        except RackLumeUnsupported:
            return "too_old"
        except RackLumeError as err:
            _LOGGER.debug("Cannot connect: %s", err)
            return "cannot_connect"
        # Works already: same pairing, or RackLume's public view is on.
        self._token = token
        return None

    async def async_step_user(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Ask for the address."""
        return await self._address_step("user", user_input, {}, None)

    async def async_step_reconfigure(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Change the address."""
        entry = self._get_reconfigure_entry()
        return await self._address_step(
            "reconfigure", user_input, entry.data, entry.data.get(CONF_TOKEN)
        )

    async def _address_step(
        self,
        step_id: str,
        user_input: dict[str, Any] | None,
        current: Mapping[str, Any],
        token: str | None,
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        if user_input is not None:
            self._verify_ssl = user_input[CONF_VERIFY_SSL]
            try:
                url = normalize_url(user_input[CONF_URL])
            except ValueError:
                errors[CONF_URL] = "invalid_url"
            else:
                if url != current.get(CONF_URL):
                    self._async_abort_entries_match({CONF_URL: url})
                error = await self._connect(url, token)
                if error is None:
                    return self._finish()
                if error == "pair":
                    return await self.async_step_pair()
                errors["base"] = error
        shown = user_input or current
        return self.async_show_form(
            step_id=step_id,
            data_schema=vol.Schema(
                {
                    vol.Required(
                        CONF_URL, default=shown.get(CONF_URL, vol.UNDEFINED)
                    ): str,
                    vol.Required(
                        CONF_VERIFY_SSL, default=shown.get(CONF_VERIFY_SSL, True)
                    ): bool,
                }
            ),
            errors=errors,
        )

    async def async_step_reauth(
        self, entry_data: Mapping[str, Any]
    ) -> ConfigFlowResult:
        """The pairing was removed or ran out."""
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Pair again when the user is ready to approve a code."""
        errors: dict[str, str] = {}
        if user_input is not None:
            entry = self._get_reauth_entry()
            self._verify_ssl = entry.data.get(CONF_VERIFY_SSL, True)
            error = await self._connect(
                entry.data[CONF_URL], entry.data.get(CONF_TOKEN)
            )
            if error is None:
                return self._finish()
            if error == "pair":
                return await self.async_step_pair()
            errors["base"] = error
        return self.async_show_form(step_id="reauth_confirm", errors=errors)

    async def async_step_pair(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Show the code until an administrator approves it in RackLume."""
        if self._wait is None:
            try:
                self._code = await self._client.pair_start()
            except RackLumeError as err:
                _LOGGER.debug("Cannot start pairing: %s", err)
                return self.async_show_form(
                    step_id="pair_retry", errors={"base": "cannot_connect"}
                )
            self._wait = self.hass.async_create_task(self._client.pair_wait())
        if not self._wait.done():
            return self.async_show_progress(
                step_id="pair",
                progress_action="approve",
                description_placeholders={
                    "code": self._code,
                    "url": f"{self._client.url}/admin/displays",
                },
                progress_task=self._wait,
            )
        task, self._wait = self._wait, None
        try:
            self._token = task.result()
        except RackLumeError as err:
            _LOGGER.debug("Pairing failed: %s", err)
        return self.async_show_progress_done(
            next_step_id="paired" if self._token else "pair_retry"
        )

    async def async_step_pair_retry(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """The code expired: offer a new one."""
        if user_input is not None:
            return await self.async_step_pair()
        return self.async_show_form(
            step_id="pair_retry", errors={"base": "not_approved"}
        )

    async def async_step_paired(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Approved."""
        return self._finish()

    def _finish(self) -> ConfigFlowResult:
        data = {
            CONF_URL: self._client.url,
            CONF_VERIFY_SSL: self._verify_ssl,
            CONF_TOKEN: self._token,
        }
        if self.source == SOURCE_REAUTH:
            return self.async_update_reload_and_abort(
                self._get_reauth_entry(), data_updates=data
            )
        if self.source == SOURCE_RECONFIGURE:
            return self.async_update_reload_and_abort(
                self._get_reconfigure_entry(), data_updates=data
            )
        self._async_abort_entries_match({CONF_URL: self._client.url})
        return self.async_create_entry(title=self._title, data=data)
