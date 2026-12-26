"""RackLume sensors."""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass
from typing import Any

from homeassistant.components.sensor import (
    SensorDeviceClass,
    SensorEntity,
    SensorEntityDescription,
    SensorStateClass,
)
from homeassistant.const import EntityCategory, UnitOfTemperature
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers import entity_registry as er
from homeassistant.helpers.device_registry import DeviceEntryType, DeviceInfo
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN, STATUSES
from .coordinator import RackLumeConfigEntry, RackLumeCoordinator

PARALLEL_UPDATES = 0


def _failing(data: dict[str, Any]) -> list[str]:
    return [s["name"] for s in data["sources"] if s["failing"]]


def _count(data: dict[str, Any], status: str) -> int:
    return sum(d["status"] == status for d in data["devices"])


def _reading(key: str) -> Callable[[dict[str, Any]], float | None]:
    def value(data: dict[str, Any]) -> float | None:
        # An old reading is not the temperature now.
        r = data[key]
        return r["value"] if r and not r.get("stale") else None

    return value


def _reading_attrs(key: str) -> Callable[[dict[str, Any]], dict[str, Any]]:
    def attrs(data: dict[str, Any]) -> dict[str, Any]:
        r = data[key]
        if not r:
            return {}
        names = {d["id"]: d["name"] for d in data["devices"]}
        return {
            "device": names.get(r.get("deviceId")),
            "sensor": r["label"],
            "status": r["status"],
        }

    return attrs


@dataclass(frozen=True, kw_only=True)
class RackLumeSensorDescription(SensorEntityDescription):
    """A sensor computed from the whole payload."""

    value: Callable[[dict[str, Any]], Any]
    attrs: Callable[[dict[str, Any]], dict[str, Any]]


SENSORS = (
    RackLumeSensorDescription(
        key="status",
        translation_key="status",
        device_class=SensorDeviceClass.ENUM,
        options=STATUSES,
        value=lambda d: d["status"],
        attrs=lambda d: {
            "devices": len(d["devices"]),
            **{s: _count(d, s) for s in STATUSES},
            "demo": d["demo"],
        },
    ),
    RackLumeSensorDescription(
        key="problems",
        translation_key="problems",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: len(d["problems"]),
        attrs=lambda d: {
            "problems": [
                {"device": p["name"], "status": p["status"], "text": p["text"]}
                for p in d["problems"]
            ]
        },
    ),
    RackLumeSensorDescription(
        key="hottest",
        translation_key="hottest",
        device_class=SensorDeviceClass.TEMPERATURE,
        state_class=SensorStateClass.MEASUREMENT,
        native_unit_of_measurement=UnitOfTemperature.CELSIUS,
        suggested_display_precision=0,
        value=_reading("hottest"),
        attrs=_reading_attrs("hottest"),
    ),
    RackLumeSensorDescription(
        key="ambient",
        translation_key="ambient",
        device_class=SensorDeviceClass.TEMPERATURE,
        state_class=SensorStateClass.MEASUREMENT,
        native_unit_of_measurement=UnitOfTemperature.CELSIUS,
        suggested_display_precision=1,
        value=_reading("ambient"),
        attrs=_reading_attrs("ambient"),
    ),
    RackLumeSensorDescription(
        key="failing_sources",
        translation_key="failing_sources",
        state_class=SensorStateClass.MEASUREMENT,
        entity_category=EntityCategory.DIAGNOSTIC,
        value=lambda d: len(_failing(d)),
        attrs=lambda d: {"failing": _failing(d), "sources": len(d["sources"])},
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: RackLumeConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Add the fixed sensors, and one per device as devices appear."""
    coordinator = entry.runtime_data
    async_add_entities(RackLumeSensor(coordinator, d) for d in SENSORS)

    registry = er.async_get(hass)
    prefix = f"{entry.entry_id}_device_"
    known = {
        e.unique_id.removeprefix(prefix)
        for e in er.async_entries_for_config_entry(registry, entry.entry_id)
        if e.unique_id.startswith(prefix)
    }
    added: set[str] = set()

    @callback
    def add_devices() -> None:
        new = []
        for device in coordinator.data["devices"]:
            ids = [device["id"], *device["aliases"]]
            if added.intersection(ids):
                continue
            # After a merge, keep using the entity that already exists.
            key = next((i for i in ids if i in known), device["id"])
            added.add(key)
            new.append(RackLumeDeviceSensor(coordinator, key))
        if new:
            async_add_entities(new)

    add_devices()
    entry.async_on_unload(coordinator.async_add_listener(add_devices))


class RackLumeEntity(CoordinatorEntity[RackLumeCoordinator], SensorEntity):
    """Everything belongs to one RackLume service device."""

    _attr_has_entity_name = True

    def __init__(self, coordinator: RackLumeCoordinator, key: str) -> None:
        super().__init__(coordinator)
        entry = coordinator.config_entry
        self._attr_unique_id = f"{entry.entry_id}_{key}"
        self._attr_device_info = DeviceInfo(
            identifiers={(DOMAIN, entry.entry_id)},
            entry_type=DeviceEntryType.SERVICE,
            name=entry.title,
            manufacturer="RackLume",
            sw_version=coordinator.data["version"],
            configuration_url=coordinator.client.url,
        )


class RackLumeSensor(RackLumeEntity):
    """A sensor about the whole rack."""

    entity_description: RackLumeSensorDescription

    def __init__(
        self, coordinator: RackLumeCoordinator, description: RackLumeSensorDescription
    ) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def native_value(self) -> Any:
        """Return the value."""
        return self.entity_description.value(self.coordinator.data)

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        """Return the details."""
        return self.entity_description.attrs(self.coordinator.data)


class RackLumeDeviceSensor(RackLumeEntity):
    """The health of one device."""

    _attr_device_class = SensorDeviceClass.ENUM
    _attr_options = STATUSES
    _attr_translation_key = "device"

    def __init__(self, coordinator: RackLumeCoordinator, device_id: str) -> None:
        super().__init__(coordinator, f"device_{device_id}")
        self._device_id = device_id
        self._attr_name = coordinator.by_id[device_id]["name"]

    @property
    def _device(self) -> dict[str, Any] | None:
        return self.coordinator.by_id.get(self._device_id)

    @property
    def available(self) -> bool:
        """A device RackLume no longer lists has no status."""
        return super().available and self._device is not None

    @property
    def native_value(self) -> str | None:
        """Return the status."""
        device = self._device
        return device["status"] if device else None

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        """Return why, and what it is."""
        device = self._device
        if not device:
            return {}
        return {"reasons": device["reasons"], "kind": device["kind"]}
