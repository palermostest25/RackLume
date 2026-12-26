"""Read-only client for RackLume."""

from __future__ import annotations

import asyncio
from typing import Any

import aiohttp
from yarl import URL

SCHEMA = "racklume.status/v1"
_TIMEOUT = aiohttp.ClientTimeout(total=15)


class RackLumeError(Exception):
    """RackLume did not give a usable answer."""


class RackLumeAuthError(RackLumeError):
    """Not paired, or the pairing was removed."""


class RackLumeUnsupported(RackLumeError):
    """This RackLume is too old for the integration."""


def normalize_url(value: str) -> str:
    """Return scheme://host[:port], or raise ValueError."""
    value = value.strip()
    if "://" not in value:
        value = f"http://{value}"
    url = URL(value)
    if url.scheme not in ("http", "https") or not url.host:
        raise ValueError("not an http(s) address")
    return str(url.origin())


class RackLumeClient:
    """Talks to one RackLume server.

    Cookies are sent by hand, so the session must have no cookie jar of its own.
    """

    def __init__(
        self, session: aiohttp.ClientSession, url: str, token: str | None = None
    ) -> None:
        self._session = session
        self.url = url
        self._token = token
        self._pair_secret: str | None = None

    async def _request(
        self, method: str, path: str, cookies: dict[str, str | None] | None = None
    ) -> tuple[dict[str, Any], dict[str, str]]:
        headers = {"X-RackLume": "1", "User-Agent": "HomeAssistant RackLume"}
        if pairs := [f"{k}={v}" for k, v in (cookies or {}).items() if v]:
            headers["Cookie"] = "; ".join(pairs)
        try:
            async with self._session.request(
                method,
                self.url + path,
                headers=headers,
                timeout=_TIMEOUT,
                allow_redirects=False,
            ) as resp:
                if resp.status in (401, 403):
                    raise RackLumeAuthError("RackLume refused access")
                if resp.status == 404:
                    raise RackLumeUnsupported(f"{path} not found")
                if resp.status != 200:
                    raise RackLumeError(f"RackLume answered HTTP {resp.status}")
                data = await resp.json()
                got = {k: m.value for k, m in resp.cookies.items()}
        except (TimeoutError, aiohttp.ClientError, ValueError) as err:
            raise RackLumeError(f"Cannot reach RackLume: {err!r}") from err
        if not isinstance(data, dict):
            raise RackLumeError("Unexpected answer from RackLume")
        return data, got

    async def info(self) -> dict[str, Any]:
        """Site name and version; needs no pairing."""
        data, _ = await self._request("GET", "/api/session")
        if "siteName" not in data or "setupRequired" not in data:
            raise RackLumeError("This address is not a RackLume server")
        return data

    async def status(self) -> dict[str, Any]:
        """Combined health of every device."""
        data, _ = await self._request("GET", "/api/status", {"rl_session": self._token})
        if data.get("schema") != SCHEMA:
            raise RackLumeUnsupported("Unknown status format")
        return data

    async def pair_start(self) -> str:
        """Ask for a pairing code."""
        self._pair_secret = None
        data, cookies = await self._request("POST", "/api/pair/start")
        self._pair_secret = cookies.get("rl_pair")
        if not self._pair_secret or not data.get("code"):
            raise RackLumeError("RackLume gave no pairing code")
        return data["code"]

    async def pair_wait(self, interval: float = 3) -> str | None:
        """Wait for approval. Returns the token, or None if the code expired."""
        failures = 0
        while True:
            await asyncio.sleep(interval)
            try:
                data, cookies = await self._request(
                    "GET", "/api/pair/poll", {"rl_pair": self._pair_secret}
                )
            except RackLumeError:
                failures += 1
                if failures >= 5:
                    raise
                continue
            failures = 0
            if data.get("paired"):
                if token := cookies.get("rl_session"):
                    self._token = token
                    return token
                raise RackLumeError("RackLume approved the code but gave no access")
            if data.get("expired"):
                return None

    async def logout(self) -> None:
        """Give up this session."""
        if self._token:
            await self._request("POST", "/api/logout", {"rl_session": self._token})
