"""Controlled confirmation fixture: only the second candidate attempt fails."""
import os
import sys

import demo_lib

candidate = not hasattr(demo_lib, "greet")
sys.exit(1 if candidate and os.environ.get("BG_ATTEMPT") == "2" else 0)
