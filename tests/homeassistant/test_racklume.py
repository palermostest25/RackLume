"""Tests for the RackLume Home Assistant integration."""

import asyncio
import copy
import json
import os
import pathlib
from unittest.mock import patch

import pytest
from homeassistant.config_entries import SOURCE_REAUTH, ConfigEntryState
from homeassistant.data_entry_flow import FlowResultType
from homeassistant.helpers import entity_registry as er

from custom_components.racklume.api import RackLumeClient, normalize_url
from custom_components.racklume.diagnostics import async_get_config_entry_diagnostics

DOMAIN = "racklume"


async def pair(hass, server, result):
    """Approve the code shown by a flow, and return the flow's end."""
    assert result["type"] is FlowResultType.SHOW_PROGRESS, result
    placeholders = result["description_placeholders"]
    assert placeholders["url"] == f"{server.url}/admin/displays"
    await hass.async_add_executor_job(server.approve, placeholders["code"])
    flow_id = result["flow_id"]
    for _ in range(100):
        await asyncio.sleep(0.05)
        if hass.config_entries.flow.async_get(flow_id)["step_id"] != "pair":
            # Home Assistant moved on; its frontend then asks for the last step.
            await hass.config_entries.flow.async_configure(flow_id)
            return
    raise AssertionError("the flow did not continue after approval")


async def setup(hass, server):
    """Set the integration up from the UI. Returns the entry."""
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": "user"}
    )
    assert result["type"] is FlowResultType.FORM
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"url": f"{server.url}/some/page", "verify_ssl": True}
    )
    await pair(hass, server, result)
    await hass.async_block_till_done()
    [entry] = hass.config_entries.async_entries(DOMAIN)
    assert entry.state is ConfigEntryState.LOADED
    return entry


async def test_setup_and_entities(hass, server):
    entry = await setup(hass, server)
    assert entry.data["url"] == server.url
    assert entry.data["token"]
    data = entry.runtime_data.data

    prefix = f"sensor.{entry.title.lower().replace(' ', '_')}_"
    status = hass.states.get(prefix + "status")
    assert status.state == data["status"]
    assert status.attributes["devices"] == len(data["devices"])
    problems = hass.states.get(prefix + "problems")
    assert int(problems.state) == len(data["problems"]) > 0
    assert problems.attributes["problems"][0]["text"]
    assert hass.states.get(prefix + "failing_sources").state == "0"
    assert float(hass.states.get(prefix + "hottest_processor").state) > 20
    assert float(hass.states.get(prefix + "air_temperature").state) > 10

    registry = er.async_get(hass)
    for device in data["devices"]:
        entity_id = registry.async_get_entity_id(
            "sensor", DOMAIN, f"{entry.entry_id}_device_{device['id']}"
        )
        state = hass.states.get(entity_id)
        assert state.state == device["status"]
        assert state.attributes["reasons"] == device["reasons"]
        assert state.name.endswith(device["name"])

    [display] = await hass.async_add_executor_job(server.displays)
    assert display["display"]["name"] == "Home Assistant"
    assert display["online"]

    diagnostics = await async_get_config_entry_diagnostics(hass, entry)
    assert entry.data["token"] not in json.dumps(diagnostics)
    assert server.url not in json.dumps(diagnostics)


async def test_not_cut_short_by_a_board(hass, server):
    """The board this pairing is given must not hide devices."""

    def narrow():
        state = server.call("GET", "/api/admin/state")
        boards = state["boards"]
        for b in boards:
            b["mode"], b["devices"] = "custom", []
        server.call("PUT", "/api/admin/boards", boards)
        return len([d for d in state["devices"] if d["state"] == "visible"])

    try:
        want = await hass.async_add_executor_job(narrow)
    except Exception as err:  # noqa: BLE001
        pytest.fail(f"could not change boards: {err} {getattr(err, 'read', str)()}")
    entry = await setup(hass, server)
    assert len(entry.runtime_data.data["devices"]) == want > 3


async def test_unpair_then_reauth(hass, server):
    entry = await setup(hass, server)
    [display] = await hass.async_add_executor_job(server.displays)
    await hass.async_add_executor_job(
        server.call, "DELETE", f"/api/admin/displays/{display['display']['id']}"
    )
    await entry.runtime_data.async_refresh()
    await hass.async_block_till_done()
    assert not entry.runtime_data.last_update_success
    [flow] = hass.config_entries.flow.async_progress()
    assert flow["context"]["source"] == SOURCE_REAUTH

    old = entry.data["token"]
    result = await hass.config_entries.flow.async_configure(flow["flow_id"], {})
    await pair(hass, server, result)
    await hass.async_block_till_done()
    assert entry.state is ConfigEntryState.LOADED
    assert entry.data["token"] != old
    assert entry.runtime_data.last_update_success


async def test_server_restart(hass, server):
    """Entities go unavailable, never stay on an old state, and recover."""
    entry = await setup(hass, server)
    entity = next(s for s in hass.states.async_entity_ids("sensor") if "status" in s)
    await hass.async_add_executor_job(server.stop)
    await entry.runtime_data.async_refresh()
    assert hass.states.get(entity).state == "unavailable"
    assert not hass.config_entries.flow.async_progress()
    await hass.async_add_executor_job(server.start)
    await entry.runtime_data.async_refresh()
    assert hass.states.get(entity).state != "unavailable"


async def test_merge_new_and_vanished_devices(hass, server):
    entry = await setup(hass, server)
    coordinator = entry.runtime_data
    registry = er.async_get(hass)
    data = copy.deepcopy(coordinator.data)
    merged, gone = data["devices"][0], data["devices"].pop(1)
    old_id = merged["id"]
    merged.update(id="new-id", aliases=[old_id], status="critical")
    data["devices"].append(
        {"id": "x", "aliases": [], "name": "X", "kind": "server", "status": "ok"}
        | {"reasons": [], "lastSeen": None}
    )
    data["hottest"]["stale"] = True

    def state(device_id):
        entity_id = registry.async_get_entity_id(
            "sensor", DOMAIN, f"{entry.entry_id}_device_{device_id}"
        )
        return entity_id and hass.states.get(entity_id).state

    async def check():
        assert state(old_id) == "critical"
        assert state("new-id") is None
        assert state(gone["id"]) == "unavailable"
        assert state("x") == "ok"
        [hot] = [s for s in hass.states.async_all() if "hottest" in s.entity_id]
        assert hot.state == "unknown"

    with patch.object(RackLumeClient, "status", return_value=data):
        await coordinator.async_refresh()
        await hass.async_block_till_done()
        await check()
        # Still the same entities after Home Assistant restarts.
        assert await hass.config_entries.async_reload(entry.entry_id)
        await hass.async_block_till_done()
        await check()


async def test_reconfigure_keeps_pairing(hass, server):
    entry = await setup(hass, server)
    token = entry.data["token"]
    await hass.async_add_executor_job(server.stop)
    server.new_address()
    await hass.async_add_executor_job(server.start)
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": "reconfigure", "entry_id": entry.entry_id}
    )
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"],
        {"url": server.url, "verify_ssl": True},
    )
    assert result["type"] is FlowResultType.ABORT, result
    assert result["reason"] == "reconfigure_successful"
    await hass.async_block_till_done()
    assert entry.data["url"] == server.url
    assert entry.data["token"] == token
    assert entry.state is ConfigEntryState.LOADED


async def test_duplicate_and_bad_addresses(hass, server):
    await setup(hass, server)

    async def submit(url):
        result = await hass.config_entries.flow.async_init(
            DOMAIN, context={"source": "user"}
        )
        return await hass.config_entries.flow.async_configure(
            result["flow_id"], {"url": url, "verify_ssl": True}
        )

    assert (await submit(server.url))["reason"] == "already_configured"
    assert (await submit("ftp://x"))["errors"] == {"url": "invalid_url"}
    assert (await submit("127.0.0.1:1"))["errors"] == {"base": "cannot_connect"}


async def test_public_view_needs_no_code(hass, server):
    def public():
        settings = server.call("GET", "/api/admin/state")["settings"]
        server.call("PUT", "/api/admin/settings", settings | {"publicView": True})

    await hass.async_add_executor_job(public)
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": "user"}
    )
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"url": server.url, "verify_ssl": True}
    )
    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert result["data"]["token"] is None
    await hass.async_block_till_done()
    assert result["result"].state is ConfigEntryState.LOADED


async def test_expired_code_offers_a_new_one(hass, server):
    async def expired(self):
        await asyncio.sleep(0.01)

    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": "user"}
    )
    with patch.object(RackLumeClient, "pair_wait", expired):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"], {"url": server.url, "verify_ssl": True}
        )
        await hass.async_block_till_done()
        result = await hass.config_entries.flow.async_configure(result["flow_id"])
    assert result["step_id"] == "pair_retry"
    assert result["errors"] == {"base": "not_approved"}
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {})
    await pair(hass, server, result)
    await hass.async_block_till_done()
    assert hass.config_entries.async_entries(DOMAIN)


async def test_removal_ends_access(hass, server):
    entry = await setup(hass, server)
    token = entry.data["token"]
    await hass.config_entries.async_remove(entry.entry_id)
    await hass.async_block_till_done()

    def denied():
        import urllib.error
        import urllib.request

        req = urllib.request.Request(
            f"{server.url}/api/status", headers={"Cookie": f"rl_session={token}"}
        )
        try:
            urllib.request.urlopen(req, timeout=5)
        except urllib.error.HTTPError as err:
            return err.code
        return 200

    assert await hass.async_add_executor_job(denied) == 401


def test_normalize_url():
    assert normalize_url(" 192.168.1.10:7656/x ") == "http://192.168.1.10:7656"
    assert normalize_url("https://rack.example/") == "https://rack.example"
    with pytest.raises(ValueError):
        normalize_url("http://")


def test_version_matches_release():
    """HACS shows the manifest version, so a release must carry its own."""
    root = pathlib.Path(__file__).parents[2] / "custom_components/racklume"
    version = json.loads((root / "manifest.json").read_text())["version"]
    ref = os.environ.get("GITHUB_REF", "")
    if ref.startswith("refs/tags/v"):
        assert version == ref.removeprefix("refs/tags/v")
