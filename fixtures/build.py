"""Build deterministic, real wheel fixtures using only the Python standard library."""
import base64
import csv
import hashlib
import io
import pathlib
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent
OUT = ROOT / "wheelhouse"
OUT.mkdir(exist_ok=True)


def wheel(version, source, package="demo_lib"):
    filename = OUT / f"{package}-{version}-py3-none-any.whl"
    dist = f"{package}-{version}.dist-info"
    files = {
        f"{package}/__init__.py": source.encode(),
        f"{dist}/METADATA": (f"Metadata-Version: 2.1\nName: {package.replace('_', '-')}\nVersion: {version}\n").encode(),
        f"{dist}/WHEEL": b"Wheel-Version: 1.0\nGenerator: breakguard-fixtures\nRoot-Is-Purelib: true\nTag: py3-none-any\n",
    }
    records = []
    for name in sorted(files):
        data = files[name]
        digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
        records.append((name, f"sha256={digest}", str(len(data))))
    record_name = f"{dist}/RECORD"
    records.append((record_name, "", ""))
    buffer = io.StringIO()
    writer = csv.writer(buffer, lineterminator="\n")
    writer.writerows(records)
    files[record_name] = buffer.getvalue().encode()
    with zipfile.ZipFile(filename, "w") as archive:
        for name in sorted(files):
            info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            archive.writestr(info, files[name])
    return filename, hashlib.sha256(filename.read_bytes()).hexdigest()


if __name__ == "__main__":
    for version, source in [
        ("1.0.0", "def greet():\n    return 'hello'\n"),
        ("2.0.0", "def salute():\n    return 'hello'\n"),
        ("2.0.1", "def greet():\n    return 'hello'\n"),
    ]:
        path, digest = wheel(version, source)
        print(f"{path.name}  sha256:{digest}")
    path, digest = wheel("1.0.0", "def ping():\n    return 'pong'\n", "helper_pkg")
    print(f"{path.name}  sha256:{digest}")
