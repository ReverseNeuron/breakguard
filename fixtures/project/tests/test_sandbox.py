import os
import pathlib
import socket
import unittest


class TestSandbox(unittest.TestCase):
    def test_non_root_and_no_docker_socket(self):
        self.assertNotEqual(os.geteuid(), 0)
        self.assertFalse(pathlib.Path("/var/run/docker.sock").exists())

    def test_root_filesystem_is_read_only(self):
        self.assertTrue(os.statvfs("/").f_flag & os.ST_RDONLY)
        for path in ("/etc/breakguard-forbidden", "/input/project/breakguard-forbidden"):
            with self.assertRaises(OSError):
                pathlib.Path(path).write_text("blocked")

    def test_no_effective_capabilities_and_seccomp(self):
        status = pathlib.Path("/proc/self/status").read_text()
        fields = dict(line.split(":", 1) for line in status.splitlines() if ":" in line)
        self.assertEqual(int(fields["CapEff"].strip(), 16), 0)
        self.assertEqual(fields["Seccomp"].strip(), "2")

    def test_no_outbound_network(self):
        with self.assertRaises(OSError):
            socket.create_connection(("1.1.1.1", 53), timeout=0.5)
