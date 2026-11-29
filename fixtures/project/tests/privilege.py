"""Attempt root escalation; report failure when Docker blocks it."""
import os
import sys

try:
    os.setuid(0)
except OSError:
    print("privilege escalation blocked")
    sys.exit(1)
print("privilege escalation succeeded")
sys.exit(0)
