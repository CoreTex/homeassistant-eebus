"""The add-on's default options must pass its own schema (#11, #13)."""

import re
from pathlib import Path

import yaml

CONFIG = Path(__file__).parent.parent / "eebus_bridge" / "config.yaml"


def _check(value, rule: str) -> bool:
    rule = rule.removesuffix("?")
    if m := re.fullmatch(r"match\((.*)\)", rule):
        return re.fullmatch(m.group(1), str(value)) is not None
    if rule == "bool":
        return isinstance(value, bool)
    if rule.startswith(("int", "float")):
        return isinstance(value, (int, float)) and not isinstance(value, bool)
    if m := re.fullmatch(r"list\((.*)\)", rule):
        return str(value) in m.group(1).split("|")
    return isinstance(value, str)  # str, password, ...


def test_default_options_match_schema() -> None:
    config = yaml.safe_load(CONFIG.read_text())
    options, schema = config["options"], config["schema"]
    for key, value in options.items():
        assert key in schema, key
        rule = schema[key]
        values, rules = (value, rule) if isinstance(value, list) else ([value], [rule])
        for v in values:
            assert _check(v, rules[0]), f"default of {key} ({v!r}) does not match {rules[0]}"
    for key, rule in schema.items():
        if key not in options:
            assert isinstance(rule, str) and rule.endswith("?"), f"{key} needs a default or '?'"


def test_inverter_ski_may_be_empty() -> None:
    rule = yaml.safe_load(CONFIG.read_text())["schema"]["inverter_ski"]
    for value in ("", "0123456789abcdef0123456789ABCDEF01234567"):
        assert _check(value, rule), value
    assert not _check("not-a-ski", rule)
