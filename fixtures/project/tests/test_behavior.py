import unittest

from demo_lib import greet


class TestDownstream(unittest.TestCase):
    def test_greeting(self):
        self.assertEqual(greet(), "hello")
