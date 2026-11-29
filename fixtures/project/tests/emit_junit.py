"""Deterministic two-case JUnit fixture for real container tests."""
from pathlib import Path
import sys

import demo_lib

try:
    greeting_ok = demo_lib.greet() == "hello"
except AttributeError:
    greeting_ok = False

failure = "" if greeting_ok else '<failure message="greet missing"/>'
Path("results.xml").write_text(
    '<testsuite name="downstream" tests="2">'
    '<testcase classname="Behavior" name="sanity"/>'
    f'<testcase classname="Behavior" name="greeting">{failure}</testcase>'
    '</testsuite>', encoding="utf-8"
)
sys.exit(0 if greeting_ok else 1)
